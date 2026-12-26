package main

import "testing"

func TestWatchdog(t *testing.T) {
	var w watchdog
	for i := 1; i <= giveUpAfter; i++ {
		want := rescueNone
		if i == reloadAfter {
			want = rescueReload
		} else if i == giveUpAfter {
			want = rescueRestart
		}
		if got := w.tick(true, false); got != want {
			t.Errorf("tick %d: %d, want %d", i, got, want)
		}
	}
	for _, reset := range [][2]bool{{true, true}, {false, false}} {
		w.missed = giveUpAfter - 1
		w.tick(reset[0], reset[1])
		if w.tick(true, false) != rescueNone {
			t.Errorf("not reset by %v", reset)
		}
	}
}
