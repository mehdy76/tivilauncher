package main

import (
	"log/slog"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/connections"
)

// Nothing here reaches the hardware: the service only looks once it runs.
func TestConnectionScreens(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	for _, screen := range []string{"wifi", "ethernet", "bluetooth"} {
		if err := l.Show(screen); err != nil || l.Snapshot().Screen != screen {
			t.Errorf("%s: %v, shows %q", screen, err, l.Snapshot().Screen)
		}
	}
	if s := l.Snapshot().Connections; s.WiFi.Status != connections.StatusUnknown || s.Ethernet != nil {
		t.Errorf("connections = %+v", s)
	}
	// Without a search, there is nothing to pair, nor to answer.
	if got := l.PairBluetooth("x"); got != connections.OutOfReach {
		t.Errorf("pairing = %q", got)
	}
	l.AnswerPairing("0000", true)
	l.SearchBluetooth()
	if l.Snapshot().Connections.Bluetooth.Searching {
		t.Error("searches without a radio")
	}
}
