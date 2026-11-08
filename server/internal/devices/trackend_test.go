package devices

import (
	"testing"

	"github.com/gesellix/bose-soundtouch/pkg/models"
)

func np(status string, pos, total int) *models.NowPlaying {
	return &models.NowPlaying{Source: "UPNP", PlayStatus: models.PlayStatus(status), Time: &models.Time{Position: pos, Total: total}}
}

func TestEndWatch(t *testing.T) {
	// Real ST300 after the 2 s gong: PLAY_STATE, position frozen at 1, total 0.
	w := EndWatch{Stalls: 3}
	for i, want := range []bool{false, false, false, true} {
		if got := w.Ended(np("PLAY_STATE", 1, 0)); got != want {
			t.Fatalf("frozen gong poll %d: %v", i, got)
		}
	}

	// Buffering at position 0 is not the end.
	w = EndWatch{Stalls: 2}
	for range 5 {
		if w.Ended(np("PLAY_STATE", 0, 0)) {
			t.Fatal("position 0 counted as end")
		}
	}

	// A paused track in the middle never ends; a running one neither.
	w = EndWatch{Stalls: 2}
	for i := range 5 {
		if w.Ended(np("PAUSE_STATE", 60, 200)) || w.Ended(np("PLAY_STATE", 61+i, 200)) {
			t.Fatal("running or paused track ended")
		}
	}

	// Frozen in the middle (stream hiccup) is not the end either.
	w = EndWatch{Stalls: 2}
	for range 4 {
		if w.Ended(np("PLAY_STATE", 100, 200)) {
			t.Fatal("frozen mid-track counted as end")
		}
	}

	if !(&EndWatch{}).Ended(np("STOP_STATE", 0, 0)) {
		t.Fatal("STOP_STATE is the end")
	}
}
