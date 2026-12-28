package rawinput

import (
	"testing"
	"time"

	"tivilauncher/internal/evdev"
	"tivilauncher/internal/evdev/evdevtest"
)

func TestSourceOf(t *testing.T) {
	remote := evdev.ID{Bus: evdev.BusBluetooth, Vendor: 0x2717, Product: 0x32B2}
	keys := evdev.CodesOf(28, 30)
	for name, c := range map[string]struct {
		info evdev.Info
		want Origin
	}{
		"a keyboard":           {evdev.Info{Name: "USB Keyboard", ID: evdev.ID{Bus: 3}, Keys: keys}, Typed},
		"the bridge":           {evdev.Info{Name: "TiviLauncher remote", ID: evdev.ID{Bus: evdev.BusVirtual}, Keys: keys}, Injected},
		"a device of its name": {evdev.Info{Name: "TiviLauncher remote", ID: evdev.ID{Bus: 3}, Keys: keys}, Typed},
		"the remote":           {evdev.Info{ID: remote, Keys: keys}, Unknown},
		"a mouse":              {evdev.Info{Keys: evdev.CodesOf(0x110, 0x111)}, Unknown},
		"the power button":     {evdev.Info{Keys: evdev.CodesOf(116)}, Unknown},
	} {
		if got := sourceOf(c.info); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestWatchOrigins(t *testing.T) {
	folder := evdevtest.New(t)
	keys := evdev.CodesOf(28, 42, 115)
	keyboard := folder.Plug("event0", evdev.Info{ID: evdev.ID{Bus: 3}, Keys: keys})
	bridge := folder.Plug("event1", evdev.Info{Name: "TiviLauncher remote", ID: evdev.ID{Bus: evdev.BusVirtual}, Keys: keys})
	got := make(chan Origin, 16)
	l, err := watchOrigins(evdev.Options{Dir: folder.Dir, Open: folder.Open}, func(o Origin) { got <- o })
	if err != nil {
		t.Fatal(err)
	}
	want := func(want Origin) {
		t.Helper()
		select {
		case o := <-got:
			if o != want {
				t.Fatalf("%v, want %v", o, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("no key of origin %v", want)
		}
	}
	keyboard.Key(0x70028, 28, evdev.Pressed)
	want(Typed)
	keyboard.Key(0x70028, 28, evdev.Repeated)
	keyboard.Key(0x70028, 28, evdev.Released)
	keyboard.Key(0x700E1, 42, evdev.Pressed)
	keyboard.Key(0x70080, 115, evdev.Pressed)
	keyboard.Key(0x70028, 28, evdev.Pressed)
	want(Typed)
	bridge.Key(0, 28, evdev.Pressed)
	want(Injected)
	if err := l.Stop(); err != nil {
		t.Error(err)
	}
	<-l.Done()
	if len(got) != 0 {
		t.Error("silent keys were told")
	}
}
