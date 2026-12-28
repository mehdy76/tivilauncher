package hotkey

import (
	"os"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"

	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/remote"
	"tivilauncher/internal/x11"
)

func TestListen(t *testing.T) {
	if os.Getenv("DISPLAY") == "" || os.Getenv("TIVILAUNCHER_X11_TESTS") != "1" {
		t.Skip("set TIVILAUNCHER_X11_TESTS=1 on a display of their own")
	}
	got := make(chan uint32, 100)
	keys := []uint32{uint32(remote.KeyF24), uint32(remote.KeyF23), uint32(remote.KeyF21), uint32(remote.KeyF20)}
	stop, err := Listen(keys, Once, func(key uint32) { got <- key })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(keys[:1], Once, func(uint32) {}); err == nil {
		t.Error("the same key was registered twice")
	}
	if _, err := Listen([]uint32{1}, Once, func(uint32) {}); err == nil {
		t.Error("accepted an unknown key")
	}
	repeats := 0
	stopVolume, err := Listen([]uint32{uint32(remote.KeyVolumeUp)}, Repeat, func(uint32) { repeats++ })
	if err != nil {
		t.Fatal(err)
	}

	c, err := x11.Shared()
	if err != nil {
		t.Fatal(err)
	}
	lock := func(code byte) {
		for _, kind := range []byte{xproto.KeyPress, xproto.KeyRelease} {
			if err := xtest.FakeInputChecked(c.Conn, kind, code, 0, c.Root, 0, 0, 0).Check(); err != nil {
				t.Fatal(err)
			}
		}
	}
	const capsLock, numLock = 66, 77
	if c.NumLock() == 0 {
		t.Error("NumLock is not found")
	}
	press := func(key remote.Key, held time.Duration) {
		_ = keyboard.Send(key, true)
		time.Sleep(held)
		_ = keyboard.Send(key, false)
	}
	expect := func(what string, key remote.Key) {
		t.Helper()
		select {
		case k := <-got:
			if k != uint32(key) {
				t.Errorf("%s: %#x instead of %#x", what, k, key)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("%s: nothing received", what)
		}
		select {
		case k := <-got:
			t.Errorf("%s: also %#x", what, k)
		case <-time.After(100 * time.Millisecond):
		}
	}
	for _, key := range keys {
		press(remote.Key(key), 0)
		expect("pressed", remote.Key(key))
	}
	lock(capsLock)
	press(remote.KeyF24, 0)
	expect("with CapsLock", remote.KeyF24)
	lock(numLock)
	press(remote.KeyF24, 0)
	expect("with both", remote.KeyF24)
	lock(capsLock)
	press(remote.KeyF24, 0)
	expect("with NumLock", remote.KeyF24)
	lock(numLock)
	press(remote.KeyF24, 1200*time.Millisecond) // X repeats after 660 ms at most
	expect("held", remote.KeyF24)

	press(remote.KeyVolumeUp, 1200*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	stopVolume()
	if repeats < 3 {
		t.Errorf("held in the mode that repeats: %d", repeats)
	}
	stop()
	stop()
	again, err := Listen(keys, Once, func(uint32) {})
	if err != nil {
		t.Fatalf("not freed: %v", err)
	}
	again()
}
