package kube

import (
	"compress/gzip"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Usage attributes the traffic to what it was for: every response body is
// counted per resource and verb (list, watch, get, patch, …) as it comes
// over the wire – gzip-compressed if the API server compressed it. What the
// TCP counter sees on top is TLS, HTTP headers and framing.
type Usage struct {
	mu    sync.Mutex
	stats map[UsageKey]*UsageStat
	start time.Time
}

// UsageKey: one kind of request.
type UsageKey struct {
	Resource string // e.g. volumes.longhorn.io, pods, nodes/proxy
	Verb     string // list, watch, get, create, patch, update, delete, …
}

// UsageStat counts the requests of one key.
type UsageStat struct {
	Requests int64
	Bytes    int64 // response bodies on the wire
	Open     int64 // requests whose body is still being read (watches)
	ring     minutes
}

// UsageMinutes: the history kept per key, in minutes.
const UsageMinutes = 60

// minutes is a ring of bytes per minute; slot i holds minute at[i].
type minutes struct {
	bytes [UsageMinutes]int64
	at    [UsageMinutes]int64
}

func (m *minutes) add(minute, n int64) {
	i := minute % UsageMinutes
	if m.at[i] != minute {
		m.at[i], m.bytes[i] = minute, 0
	}
	m.bytes[i] += n
}

// last returns the bytes of the n minutes up to and including minute,
// oldest first.
func (m *minutes) last(minute int64, n int) []int64 {
	n = min(n, UsageMinutes)
	out := make([]int64, n)
	for k := range n {
		mm := minute - int64(n-1-k)
		if mm < 0 {
			continue
		}
		if i := mm % UsageMinutes; m.at[i] == mm {
			out[k] = m.bytes[i]
		}
	}
	return out
}

// NewUsage starts counting now.
func NewUsage() *Usage { return &Usage{stats: map[UsageKey]*UsageStat{}, start: time.Now()} }

// Start is when counting began.
func (u *Usage) Start() time.Time { return u.start }

// Snapshot copies the counters, largest first.
func (u *Usage) Snapshot() []UsageEntry {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := make([]UsageEntry, 0, len(u.stats))
	now := u.minute(time.Now())
	for k, s := range u.stats {
		out = append(out, UsageEntry{UsageKey: k, Requests: s.Requests, Bytes: s.Bytes, Open: s.Open,
			Minutes: s.ring.last(now, UsageMinutes)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bytes != out[j].Bytes {
			return out[i].Bytes > out[j].Bytes
		}
		return out[i].Resource+out[i].Verb < out[j].Resource+out[j].Verb
	})
	return out
}

// UsageEntry is one line of a snapshot.
type UsageEntry struct {
	UsageKey
	Requests, Bytes, Open int64
	// Minutes: bytes per minute, the last UsageMinutes up to the current
	// (unfinished) one, oldest first; minutes before the start are 0.
	Minutes []int64
}

func (u *Usage) minute(t time.Time) int64 { return int64(t.Sub(u.start) / time.Minute) }

func (u *Usage) stat(k UsageKey) *UsageStat {
	s := u.stats[k]
	if s == nil {
		s = &UsageStat{}
		u.stats[k] = s
	}
	return s
}

func (u *Usage) add(k UsageKey, n int64, now time.Time) {
	u.mu.Lock()
	s := u.stat(k)
	s.Bytes += n
	s.ring.add(u.minute(now), n)
	u.mu.Unlock()
}

// RequestKey classifies an API request by its URL: the resource
// (group-qualified, subresources like nodes/proxy kept) and the verb.
func RequestKey(r *http.Request) UsageKey {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	group := ""
	switch {
	case len(parts) >= 2 && parts[0] == "api":
		parts = parts[2:] // api/v1/…
	case len(parts) >= 3 && parts[0] == "apis":
		group, parts = parts[1], parts[3:] // apis/group/version/…
	default:
		return UsageKey{Resource: "/" + strings.Join(parts, "/"), Verb: strings.ToLower(r.Method)}
	}
	if len(parts) >= 2 && parts[0] == "namespaces" && len(parts) > 2 {
		parts = parts[2:]
	}
	if len(parts) == 0 {
		return UsageKey{Resource: "discovery", Verb: "get"}
	}
	res, named := parts[0], len(parts) >= 2
	if len(parts) >= 3 {
		res += "/" + parts[2] // subresource: nodes/proxy, pods/log, …
	}
	if group != "" {
		if i := strings.Index(res, "/"); i >= 0 {
			res = res[:i] + "." + group + res[i:]
		} else {
			res += "." + group
		}
	}
	verb := map[string]string{http.MethodPost: "create", http.MethodPut: "update", http.MethodPatch: "patch", http.MethodDelete: "delete"}[r.Method]
	if verb == "" {
		switch {
		case r.URL.Query().Get("watch") == "true" || r.URL.Query().Get("watch") == "1":
			verb = "watch"
		case named:
			verb = "get"
		default:
			verb = "list"
		}
	}
	if verb == "delete" && !named {
		verb = "deletecollection"
	}
	return UsageKey{Resource: res, Verb: verb}
}

type usageRT struct {
	next http.RoundTripper
	u    *Usage
}

// RoundTrip counts the response body before it is decompressed: it asks
// for gzip itself (the http.Transport then leaves the body alone) and
// unpacks it after counting.
func (t *usageRT) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Header.Get("Upgrade") != "" { // exec, port-forward
		return t.next.RoundTrip(r)
	}
	k := RequestKey(r)
	ours := false
	if r.Header.Get("Accept-Encoding") == "" && r.Header.Get("Range") == "" {
		r = r.Clone(r.Context())
		r.Header.Set("Accept-Encoding", "gzip")
		ours = true
	}
	t.u.mu.Lock()
	s := t.u.stat(k)
	s.Requests++
	s.Open++
	t.u.mu.Unlock()
	resp, err := t.next.RoundTrip(r)
	if err != nil || resp.StatusCode == http.StatusSwitchingProtocols {
		t.u.done(k)
		return resp, err
	}
	body := &countingBody{rc: resp.Body, u: t.u, k: k}
	resp.Body = body
	if ours && strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		resp.Header.Del("Content-Encoding")
		resp.Header.Del("Content-Length")
		resp.ContentLength = -1
		resp.Uncompressed = true
		resp.Body = &gunzipBody{src: body}
	}
	return resp, nil
}

func (u *Usage) done(k UsageKey) {
	u.mu.Lock()
	u.stat(k).Open--
	u.mu.Unlock()
}

type countingBody struct {
	rc     io.ReadCloser
	u      *Usage
	k      UsageKey
	closed atomic.Bool
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	if n > 0 {
		b.u.add(b.k, int64(n), time.Now())
	}
	return n, err
}

func (b *countingBody) Close() error {
	if b.closed.CompareAndSwap(false, true) {
		b.u.done(b.k)
	}
	return b.rc.Close()
}

// gunzipBody decompresses lazily (the gzip header is read on the first
// Read, not while RoundTrip returns – a watch may send nothing for long).
type gunzipBody struct {
	src *countingBody
	zr  *gzip.Reader
	err error
}

func (g *gunzipBody) Read(p []byte) (int, error) {
	if g.zr == nil && g.err == nil {
		g.zr, g.err = gzip.NewReader(g.src)
	}
	if g.err != nil {
		return 0, g.err
	}
	return g.zr.Read(p)
}

func (g *gunzipBody) Close() error { return g.src.Close() }
