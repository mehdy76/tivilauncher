package main

import (
	"log/slog"
	"slices"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/phone"
)

// The real mouse is the one of whoever runs the tests.
func TestTheMouseOfAPhone(t *testing.T) {
	real := sendMouse
	t.Cleanup(func() { sendMouse = real })
	var did []keyboard.MouseEvent
	sendMouse = func(e keyboard.MouseEvent) error {
		did = append(did, e)
		return nil
	}
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	for _, m := range []phone.Mouse{{X: 2, Y: -3}, {Wheel: 120, Tilt: -120}, {Button: "left", Down: true}, {Button: "right"}} {
		if err := l.phoneMouse(m); err != nil {
			t.Fatal(err)
		}
	}
	want := []keyboard.MouseEvent{{X: 2, Y: -3}, {Wheel: 120, Tilt: -120}, {Left: true, Down: true}, {Right: true}}
	if !slices.Equal(did, want) {
		t.Errorf("sent %+v", did)
	}
}
