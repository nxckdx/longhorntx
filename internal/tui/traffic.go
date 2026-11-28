package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/nxckdx/longhorntx/internal/format"
	"github.com/nxckdx/longhorntx/internal/kube"
)

// The traffic page ($): what the bytes in the header were for – response
// bodies by resource and verb as they came over the wire (gzip included),
// their rate and the last half hour per minute. Counted in the transport,
// costs nothing.

const trafficSpark = 30 // minutes in the per-row sparkline

func (m *model) usage() []kube.UsageEntry {
	if m.client == nil || m.client.Cluster.Usage == nil {
		return nil
	}
	return m.client.Cluster.Usage.Snapshot()
}

func (m *model) trafficCols() []col {
	return []col{{"RESOURCE", 0, 3}, {"VERB", 8, 0}, {"REQUESTS", 8, 0}, {"OPEN", 5, 0}, {"RECEIVED", 10, 0},
		{"SHARE", 6, 0}, {"PER MIN", 10, 0}, {"LAST 30 MIN", trafficSpark + 1, 0}}
}

func (m *model) trafficRows() []row {
	us := m.usage()
	rx := m.client.Cluster.Traffic.RX()
	valid := m.rateMinutes()
	var body int64
	var rows []row
	for _, u := range us {
		body += u.Bytes
		open := "-"
		if u.Open > 0 {
			open = fmt.Sprint(u.Open)
		}
		rows = append(rows, row{cells: []string{u.Resource, u.Verb, fmt.Sprint(u.Requests), open, format.Bytes(u.Bytes),
			share(u.Bytes, rx), rate(u.Minutes, valid), spark(u.Minutes[len(u.Minutes)-trafficSpark:])}})
	}
	if rx > body {
		rows = append(rows, row{cells: []string{"(TLS, headers, framing)", "", "", "", format.Bytes(rx - body), share(rx-body, rx), "", ""}})
	}
	return rows
}

func (m *model) trafficTitle() string {
	t := " " + sBold.Render("Traffic") + sDim.Render("  what the bytes were for: response bodies per resource as they came over the wire (gzip included)")
	if m.client == nil || m.client.Cluster.Usage == nil {
		return t
	}
	u := m.client.Cluster.Usage
	since := time.Since(u.Start())
	t += sDim.Render(fmt.Sprintf(" · since %s ago: ↓ %s ↑ %s", format.Duration(since.Round(time.Second)),
		format.Bytes(m.client.Cluster.Traffic.RX()), format.Bytes(m.client.Cluster.Traffic.TX())))
	return t
}

// trafficTimeline: all bodies per minute for the last hour, one line.
func (m *model) trafficTimeline() string {
	total := make([]int64, kube.UsageMinutes)
	for _, u := range m.usage() {
		for i, n := range u.Minutes {
			total[i] += n
		}
	}
	w := min(kube.UsageMinutes, max(m.width-100, 10))
	last := total[len(total)-w:]
	var peak int64
	for _, n := range last[:len(last)-1] {
		peak = max(peak, n)
	}
	return " " + sDim.Render(fmt.Sprintf("last %d min ", w)) + fg(cInfo, spark(last)) +
		sDim.Render(fmt.Sprintf("  last minute %s · peak %s/min · PER MIN: last 5 full minutes, not the startup one", format.Bytes(lastFull(total)), format.Bytes(peak)))
}

// rateMinutes: full minutes after the first one – the first holds the
// startup lists, which would make a one-time LIST look like a rate.
func (m *model) rateMinutes() int {
	return int(time.Since(m.client.Cluster.Usage.Start())/time.Minute) - 1
}

// rate: average bytes per minute of the last full minutes (at most 5 and
// at most valid; the running minute does not count).
func rate(mins []int64, valid int) string {
	full := mins[:len(mins)-1]
	n := min(5, valid, len(full))
	if n <= 0 {
		return "-"
	}
	full = full[len(full)-n:]
	var sum int64
	for _, n := range full {
		sum += n
	}
	if sum == 0 {
		return "-"
	}
	return format.Bytes(sum / int64(len(full)))
}

func lastFull(mins []int64) int64 {
	if len(mins) < 2 {
		return 0
	}
	return mins[len(mins)-2]
}

func share(n, total int64) string {
	if total <= 0 {
		return "-"
	}
	return fmt.Sprintf("%.0f %%", float64(n)*100/float64(total))
}

// spark draws values as block characters scaled to their maximum; zero
// stays blank so quiet minutes are visibly quiet.
func spark(v []int64) string {
	const blocks = "▁▂▃▄▅▆▇█"
	var peak int64
	for _, n := range v {
		peak = max(peak, n)
	}
	var b strings.Builder
	for _, n := range v {
		switch {
		case n == 0 || peak == 0:
			b.WriteByte(' ')
		default:
			i := int(float64(n) / float64(peak) * 7.999)
			b.WriteString(string([]rune(blocks)[i]))
		}
	}
	return b.String()
}
