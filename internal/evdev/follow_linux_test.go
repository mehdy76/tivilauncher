package evdev_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tivilauncher/internal/evdev"
	"tivilauncher/internal/evdev/evdevtest"
	"tivilauncher/internal/remote"
)

func wait[T comparable](t *testing.T, from <-chan T, want T) {
	t.Helper()
	select {
	case got := <-from:
		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("nothing instead of %v", want)
	}
}

func TestFollow(t *testing.T) {
	folder := evdevtest.New(t)
	first := folder.Plug("event0", evdev.Info{Name: "first"})
	folder.Plug("event1", evdev.Info{Name: "other"})
	folder.Plug("mouse0", evdev.Info{Name: "not an event"})
	got := make(chan string, 16)
	f, err := evdev.Follow(evdev.Options{Dir: folder.Dir, Open: folder.Open, Take: func(d *evdev.Device) *evdev.Handler {
		got <- "take " + d.Name
		if d.Name == "other" {
			return nil
		}
		return &evdev.Handler{
			Frame: func(frame evdev.Frame) { got <- d.Name + " says" },
			Lost:  func() { got <- d.Name + " lost" },
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	wait(t, got, "take first")
	wait(t, got, "take other")
	first.Send(evdev.Event{Type: evdev.TypeKey, Code: 28, Value: 1})
	wait(t, got, "first says")
	first.Unplug()
	wait(t, got, "first lost")

	// Another one takes its name.
	second := folder.Plug("event0", evdev.Info{Name: "second"})
	wait(t, got, "take second")
	if err := os.Chmod(filepath.Join(folder.Dir, "event0"), 0o644); err != nil { // already open
		t.Fatal(err)
	}
	second.Send()
	wait(t, got, "second says")
	if err := f.Stop(); err != nil || f.Err() != nil {
		t.Error(err, f.Err())
	}
	wait(t, got, "second lost")
	if len(got) != 0 {
		t.Error("also", <-got)
	}
}

// udev gives the rights after the device came.
func TestFollowOpensLater(t *testing.T) {
	folder := evdevtest.New(t)
	refused := make(chan bool, 1)
	refused <- true
	taken := make(chan string, 1)
	f, err := evdev.Follow(evdev.Options{Dir: folder.Dir, Open: func(path string) (*evdev.Device, error) {
		select {
		case <-refused:
			taken <- "refused"
			return nil, os.ErrPermission
		default:
			return folder.Open(path)
		}
	}, Take: func(d *evdev.Device) *evdev.Handler {
		taken <- d.Name
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Stop() }()
	folder.Plug("event5", evdev.Info{Name: "late"})
	wait(t, taken, "refused")
	if err := os.Chmod(filepath.Join(folder.Dir, "event5"), 0o644); err != nil {
		t.Fatal(err)
	}
	wait(t, taken, "late")
}

func TestFollowWithoutFolder(t *testing.T) {
	nothing := func(*evdev.Device) *evdev.Handler { return nil }
	if _, err := evdev.Follow(evdev.Options{Dir: filepath.Join(t.TempDir(), "none"), Take: nothing}); !errors.Is(err, os.ErrNotExist) {
		t.Error(err)
	}
	dir := filepath.Join(t.TempDir(), "input")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := evdev.Follow(evdev.Options{Dir: dir, Take: nothing})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	select {
	case <-f.Done():
		if f.Err() == nil {
			t.Error("ended without a reason")
		}
	case <-time.After(5 * time.Second):
		t.Error("still follows a folder that is gone")
	}
	_ = f.Stop()
}

// A real device, if this computer lets us open one.
func TestOpen(t *testing.T) {
	if _, err := evdev.Open(os.DevNull); err == nil {
		t.Error("/dev/null taken for a device")
	}
	paths, _ := filepath.Glob(evdev.Dir + "/event*")
	for _, path := range paths {
		d, err := evdev.Open(path)
		if err != nil {
			continue
		}
		defer d.Close()
		if _, err := d.Held(); err != nil || d.Refresh() != nil {
			t.Errorf("%s: %v", path, err)
		}
		t.Logf("%s: %q %+v", path, d.Name, d.ID)
	}
}

// What the keyboard types comes back from the kernel, if this computer lets us make
// one. Grabbed, so that nobody else receives it.
func TestKeyboard(t *testing.T) {
	type key struct {
		code  uint16
		value int32
	}
	ready, keys := make(chan bool, 1), make(chan key, 4)
	f, err := evdev.Follow(evdev.Options{Take: func(d *evdev.Device) *evdev.Handler {
		if !d.IsOurs() {
			return nil
		}
		ready <- d.Grab() == nil
		return &evdev.Handler{Frame: func(frame evdev.Frame) {
			for _, e := range frame.Events {
				keys <- key{e.Code, e.Value}
			}
		}}
	}})
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = f.Stop() }()
	keyboard, err := evdev.NewKeyboard()
	if err != nil {
		t.Skip(err)
	}
	defer keyboard.Close()
	wait(t, ready, true)
	for _, value := range []int32{evdev.Pressed, evdev.Repeated, evdev.Released} {
		if err := keyboard.Send(remote.KeyF22, value); err != nil {
			t.Fatal(err)
		}
		wait(t, keys, key{192, value})
	}
}
