package tui

import "testing"

func TestSparkAndRate(t *testing.T) {
	if got := spark([]int64{0, 1, 4, 8}); got != " ▁▄█" {
		t.Errorf("spark %q", got)
	}
	if got := spark([]int64{0, 0}); got != "  " {
		t.Errorf("quiet %q", got)
	}
	// the running minute (last) does not count; 5 full minutes average
	if got := rate([]int64{100, 1024, 1024, 1024, 1024, 1024, 99999}, 9); got != "1 KiB" {
		t.Errorf("rate %q", got)
	}
	if got := rate([]int64{0, 0, 5}, 9); got != "-" {
		t.Errorf("quiet rate %q", got)
	}
	// two full minutes after the startup minute: those two
	if got := rate([]int64{0, 0, 0, 99999, 2048, 0, 7}, 2); got != "1 KiB" {
		t.Errorf("young rate %q", got)
	}
	if got := rate([]int64{0, 0, 99999, 5}, 0); got != "-" {
		t.Errorf("startup minute only: %q", got)
	}
}
