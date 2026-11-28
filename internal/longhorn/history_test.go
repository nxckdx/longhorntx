package longhorn

import (
	"strings"
	"testing"
	"time"
)

// A node restart fails the replicas of all its volumes at once: one info
// for the node, not a "bad disk?" warning for every volume. Failures of one
// volume on their own still count.
func TestHistoryFindingsNodeOutage(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	var ev []HistoryEvent
	fail := func(at time.Time, vol, text, node string) {
		ev = append(ev, HistoryEvent{At: at, Kind: HistReplicaFailed, Volume: vol, PVC: "ns/" + vol, Text: text, Node: node})
	}
	// three restarts of n1, five volumes each (old agent: node only in the text)
	for d := 1; d <= 3; d++ {
		at := now.Add(-time.Duration(d) * 24 * time.Hour)
		for i, v := range []string{"a", "b", "c", "d", "e"} {
			fail(at.Add(time.Duration(i)*time.Minute), v, "replica on n1:/var/lib/longhorn/ failed", "")
		}
	}
	// a bad disk: x fails alone on n2, again and again
	for h := 1; h <= 3; h++ {
		fail(now.Add(-time.Duration(h)*5*time.Hour), "x", "replica on n2:/d failed", "n2")
	}
	// too old
	fail(now.Add(-8*24*time.Hour), "y", "replica on n2:/d failed", "n2")
	f := historyFindings(ev, now)
	if len(f) != 2 {
		t.Fatalf("%+v", f)
	}
	if f[0].Object != "n1" || f[0].Severity != SevInfo || !strings.Contains(f[0].Message, "failed together 3 times") || !strings.Contains(f[0].Message, "up to 5 volumes") {
		t.Errorf("node: %+v", f[0])
	}
	if f[1].Object != "ns/x" || f[1].Severity != SevWarning || !strings.Contains(f[1].Message, "replicas failed 3 times") {
		t.Errorf("volume: %+v", f[1])
	}
}
