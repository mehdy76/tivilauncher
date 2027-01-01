package main

import (
	"testing"

	"tivilauncher/internal/remote"
)

func TestPressed(t *testing.T) {
	b := &bridge{cfg: remote.Config{Handle: 0x30}}
	for i, step := range []struct {
		handle uint16
		button remote.Button
		want   bool
	}{
		{0x30, remote.ButtonOK, true},
		{0x30, remote.ButtonOK, false}, // still held
		{0x31, remote.ButtonUp, false}, // not the remote
		{0x30, remote.ButtonOK, false},
		{0x30, remote.ButtonNone, false},
		{0x30, remote.ButtonOK, true},
		{0x30, remote.ButtonUp, true}, // without a release between
	} {
		if got := b.pressed(remote.Report{Handle: step.handle, Button: step.button}); got != step.want {
			t.Errorf("step %d: %v, want %v", i, got, step.want)
		}
	}
}
