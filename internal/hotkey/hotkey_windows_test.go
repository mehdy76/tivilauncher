package hotkey

import (
	"testing"
	"time"

	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/remote"
)

// Neither Windows nor TiviLauncher uses F22.
func TestListen(t *testing.T) {
	got := make(chan uint32, 1)
	stop, err := Listen([]uint32{uint32(remote.KeyF22)}, Once, func(key uint32) {
		select {
		case got <- key:
		default: // the tests of package keyboard send it too
		}
	})
	if err != nil {
		t.Skipf("the key is taken: %v", err)
	}
	if _, err := Listen([]uint32{uint32(remote.KeyF22)}, Once, func(uint32) {}); err == nil {
		t.Error("the same key was registered twice")
	}
	_ = keyboard.Send(remote.KeyF22, true)
	_ = keyboard.Send(remote.KeyF22, false)
	select {
	case key := <-got:
		if key != uint32(remote.KeyF22) {
			t.Errorf("key = %#x", key)
		}
	case <-time.After(2 * time.Second):
		t.Error("hotkey not received")
	}
	stop()
	stop()
}
