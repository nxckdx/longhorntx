package kube

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRequestKey(t *testing.T) {
	for url, want := range map[string]UsageKey{
		"/apis/longhorn.io/v1beta2/namespaces/longhorn-system/volumes":              {"volumes.longhorn.io", "list"},
		"/apis/longhorn.io/v1beta2/namespaces/longhorn-system/volumes?watch=true":   {"volumes.longhorn.io", "watch"},
		"/apis/longhorn.io/v1beta2/namespaces/longhorn-system/volumes/pvc-1":        {"volumes.longhorn.io", "get"},
		"/api/v1/nodes/n1/proxy/stats/summary":                                      {"nodes/proxy", "get"},
		"/api/v1/namespaces/app/pods/web-1/log":                                     {"pods/log", "get"},
		"/api/v1/namespaces/app/events?fieldSelector=x":                             {"events", "list"},
		"/apis/coordination.k8s.io/v1/namespaces/longhorn-system/leases/lhtx-agent": {"leases.coordination.k8s.io", "get"},
		"/apis/lhtx.io/v1alpha1/volumedigests/x/status":                             {"volumedigests.lhtx.io/status", "get"},
		"/version": {"/version", "get"},
		"/api/v1":  {"discovery", "get"},
	} {
		r := httptest.NewRequest(http.MethodGet, url, nil)
		if got := RequestKey(r); got != want {
			t.Errorf("%s: %+v, want %+v", url, got, want)
		}
	}
	r := httptest.NewRequest(http.MethodPatch, "/apis/longhorn.io/v1beta2/namespaces/longhorn-system/volumes/v", nil)
	if k := RequestKey(r); k.Verb != "patch" {
		t.Errorf("patch: %+v", k)
	}
}

// The gzip body is counted as it came over the wire, the caller reads it
// unpacked.
func TestUsageCountsCompressed(t *testing.T) {
	payload := strings.Repeat(`{"kind":"Volume"}`, 2000)
	var z bytes.Buffer
	zw := gzip.NewWriter(&z)
	_, _ = zw.Write([]byte(payload))
	_ = zw.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") == "gzip" {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(z.Bytes())
			return
		}
		_, _ = w.Write([]byte(payload))
	}))
	defer srv.Close()
	u := NewUsage()
	c := &http.Client{Transport: &usageRT{next: http.DefaultTransport, u: u}}
	resp, err := c.Get(srv.URL + "/apis/longhorn.io/v1beta2/namespaces/longhorn-system/volumes")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != payload {
		t.Fatalf("body not unpacked: %d bytes", len(b))
	}
	s := u.Snapshot()
	if len(s) != 1 || s[0].Resource != "volumes.longhorn.io" || s[0].Verb != "list" || s[0].Requests != 1 ||
		s[0].Bytes != int64(z.Len()) || s[0].Open != 0 {
		t.Fatalf("%+v (gzip %d)", s, z.Len())
	}
	if m := s[0].Minutes; len(m) != UsageMinutes || m[len(m)-1] != int64(z.Len()) {
		t.Errorf("minutes %v", m[len(m)-3:])
	}
}

func TestUsageMinutesRing(t *testing.T) {
	u := NewUsage()
	k := UsageKey{"x", "watch"}
	u.add(k, 5, u.start)
	u.add(k, 7, u.start.Add(2*time.Minute))
	u.add(k, 9, u.start.Add(time.Duration(UsageMinutes+2)*time.Minute)) // wraps onto minute 2's slot
	got := u.stats[k].ring.last(int64(UsageMinutes+2), 3)
	if got[0] != 0 || got[1] != 0 || got[2] != 9 {
		t.Errorf("after wrap %v", got)
	}
	if old := u.stats[k].ring.last(2, 3); old[0] != 5 || old[2] != 0 {
		t.Errorf("old minutes are gone after the wrap: %v", old)
	}
}
