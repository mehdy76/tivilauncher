package keyboard

import (
	"testing"
	"unsafe"

	"tivilauncher/internal/remote"
)

func TestInputLayout(t *testing.T) {
	var in keyboardInput
	if size := unsafe.Sizeof(in); size != inputStructureSize {
		t.Errorf("INPUT size = %d", size)
	}
	if offset := unsafe.Offsetof(in.VK); offset != 8 {
		t.Errorf("ki offset = %d", offset)
	}
	if offset := unsafe.Offsetof(in.ExtraInfo); offset != 24 {
		t.Errorf("dwExtraInfo offset = %d", offset)
	}
}

func TestEveryNamedKeyCanBeInjected(t *testing.T) {
	for _, key := range remote.AllKeys() {
		if _, err := newInput(key, true); err != nil {
			t.Error(err)
		}
	}
}

func TestInputFlags(t *testing.T) {
	right, _ := newInput(remote.KeyRight, false)
	if right.Flags != eventExtendedKey|eventKeyUp || right.Scan != 0x4D {
		t.Errorf("right up = %+v", right)
	}
	enter, _ := newInput(remote.KeyEnter, true)
	if enter.Flags != 0 || enter.Scan != 0x1C {
		t.Errorf("enter down = %+v", enter)
	}
}

func TestGhostCandidate(t *testing.T) {
	for _, c := range []struct {
		name            string
		vk, scan, flags uint32
		want            bool
		down            bool
	}{
		{"OK ghost down", 0x27, 0x4D, 0x01, true, true},
		{"OK ghost up", 0x27, 0x4D, 0x81, true, false},
		{"Home ghost", 0x85, 0x6D, 0x00, true, true},
		{"Mic ghost", 0x5D, 0x5D, 0x01, true, true},
		{"our own injection", 0x27, 0x4D, 0x11, false, false},
		{"keypad 6 without NumLock", 0x27, 0x4D, 0x00, false, false},
		{"another key", 0x25, 0x4B, 0x01, false, false},
	} {
		ghost, ok := ghostCandidate(c.vk, c.scan, c.flags)
		if ok != c.want || (ok && ghost.Down != c.down) {
			t.Errorf("%s: got %+v, %v", c.name, ghost, ok)
		}
	}
}

func TestPassThrough(t *testing.T) {
	if !passThrough(true, true) || passThrough(true, false) || passThrough(false, true) {
		t.Error("only a key-down with a modifier held may bypass the engine")
	}
}

// Installs the real hook. Neither Windows nor TiviLauncher uses F22, unlike F24, which is Home.
func TestHookLifecycle(t *testing.T) {
	for range 3 {
		h, err := Install()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Install(); err == nil {
			t.Error("a second hook was accepted")
		}
		if err := Send(remote.KeyF22, true); err != nil {
			t.Error(err)
		}
		if err := Send(remote.KeyF22, false); err != nil {
			t.Error(err)
		}
		h.Close()
	}
}
