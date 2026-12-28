package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/evdev"
	"tivilauncher/internal/evdev/evdevtest"
	"tivilauncher/internal/remote"
)

// theRemote is as Linux should show it: see the table of buttons_linux.go.
func theRemote() evdev.Info {
	info := evdev.Info{Name: "Xiaomi RC", ID: evdev.ID{Bus: evdev.BusBluetooth, Vendor: 0x2717, Product: 0x32B2}, Keys: evdev.CodesOf()}
	for _, b := range buttons {
		info.Keys[b.code/8] |= 1 << (b.code % 8)
	}
	return info
}

// The codes of the table are the ones that were measured on the remote.
func TestButtonsAreTheMeasuredOnes(t *testing.T) {
	data, err := os.ReadFile("../../testdata/xiaomi-32b2.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Buttons []struct{ Name, Press string }
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Buttons) != len(buttons) {
		t.Errorf("%d buttons, %d measured", len(buttons), len(fixture.Buttons))
	}
	for _, b := range fixture.Buttons {
		report, err := hex.DecodeString(b.Press)
		if err != nil {
			t.Fatal(err)
		}
		if got := buttonOf(0x70000|int32(report[2]), 0); got.String() != b.Name {
			t.Errorf("%s: %v", b.Name, got)
		}
	}
	for _, b := range buttons {
		if got := buttonOf(0, b.code); got != b.button {
			t.Errorf("code %d: %v, want %v", b.code, got, b.button)
		}
	}
	if buttonOf(0x70004, 30) != remote.ButtonNone {
		t.Error("the letter A is a button")
	}
}

func TestDecoder(t *testing.T) {
	scan := func(usage int32) evdev.Event {
		return evdev.Event{Type: evdev.TypeMisc, Code: evdev.MiscScan, Value: usage}
	}
	key := func(code uint16, value int32) evdev.Event {
		return evdev.Event{Type: evdev.TypeKey, Code: code, Value: value}
	}
	var d decoder
	for _, c := range []struct {
		name   string
		events []evdev.Event
		want   string
	}{
		{"press", []evdev.Event{scan(0x70028), key(28, 1)}, "ok"},
		{"repeat of the kernel", []evdev.Event{key(28, 2)}, ""},
		{"straight to another", []evdev.Event{scan(0x70028), key(28, 0), scan(0x70052), key(103, 1)}, "none up"},
		{"another first", []evdev.Event{scan(0x70051), key(108, 1), scan(0x70052), key(103, 0)}, "down"},
		{"release", []evdev.Event{scan(0x70051), key(108, 0)}, "none"},
		{"moved by a table of udev", []evdev.Event{scan(0x70066), key(148, 1)}, "power"},
		{"and released", []evdev.Event{scan(0x70066), key(148, 0)}, "none"},
		{"not in the table", []evdev.Event{scan(0x70004), key(30, 1)}, "unknown"},
		{"nor its release", []evdev.Event{scan(0x70004), key(30, 0)}, ""},
	} {
		var got []string
		for _, p := range d.frame(c.events) {
			if p.unknown {
				got = append(got, "unknown")
			} else {
				got = append(got, p.Button.String())
			}
		}
		if text := strings.Join(got, " "); text != c.want {
			t.Errorf("%s: %q, want %q", c.name, text, c.want)
		}
	}
}

// typed stands for the keyboard, and writes what it gets.
type typed struct{ keys chan string }

func (t typed) Send(key remote.Key, value int32) error {
	t.keys <- fmt.Sprint(key, [...]string{" up", " down", " again"}[value])
	return nil
}
func (t typed) Close() { t.keys <- "closed" }

type rig struct {
	t      *testing.T
	folder *evdevtest.Folder
	keys   chan string
	b      *bridge
	out    bytes.Buffer
	cancel context.CancelFunc
	done   chan error
}

// startRig runs a bridge on made up devices.
func startRig(t *testing.T, change func(*rig)) *rig {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	cfg := remote.DefaultConfig()
	cfg.HoldDelay, cfg.RepeatDelay, cfg.RepeatInterval = 200*time.Millisecond, 200*time.Millisecond, 50*time.Millisecond
	r := &rig{t: t, folder: evdevtest.New(t), keys: make(chan string, 256), done: make(chan error, 1)}
	r.b = &bridge{cfg: cfg, log: slog.New(slog.DiscardHandler)}
	r.b.options = evdev.Options{Dir: r.folder.Dir, Open: r.folder.Open}
	r.b.typing = func() (typist, error) { return typed{r.keys}, nil }
	r.b.bluez = func(address string) bool { return address == "aa:bb" }
	if change != nil {
		change(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	r.cancel = cancel
	go func() { r.done <- r.b.run(ctx) }()
	return r
}

func (r *rig) want(keys ...string) {
	r.t.Helper()
	for _, want := range keys {
		select {
		case got := <-r.keys:
			if got != want {
				r.t.Fatalf("%q, want %q", got, want)
			}
		case <-time.After(5 * time.Second):
			r.t.Fatalf("no %q", want)
		}
	}
}

func (r *rig) quiet() {
	r.t.Helper()
	select {
	case got := <-r.keys:
		r.t.Fatalf("%q, want nothing", got)
	case <-time.After(300 * time.Millisecond):
	}
}

func (r *rig) stop() {
	r.t.Helper()
	r.cancel()
	select {
	case err := <-r.done:
		if err != nil {
			r.t.Error(err)
		}
	case <-time.After(5 * time.Second):
		r.t.Fatal("does not stop")
	}
}

func TestBridge(t *testing.T) {
	r := startRig(t, nil)
	r.folder.Plug("event0", evdev.Info{Name: "keyboard", ID: evdev.ID{Bus: 3}, Keys: evdev.CodesOf(28)}).Key(0x70028, 28, 1)
	device := r.folder.Plug("event1", theRemote())
	tap := func(usage uint32, code uint16) {
		device.Key(usage, code, 1)
		device.Key(usage, code, 0)
	}
	tap(0x70028, 28)
	r.want("enter down", "enter up")
	tap(0x70066, 116)
	r.want("f23 down", "f23 up")
	tap(0x7003E, 63)
	r.want("f21 down", "f21 up")
	tap(0x7004A, 102)
	r.want("f24 down", "f24 up")
	tap(0x700F1, 158)
	r.want("escape down", "escape up")

	device.Key(0x7004A, 102, 1)
	r.want("f20 down")
	device.Key(0x7004A, 102, 0)
	r.want("f20 up")
	device.Key(0x70051, 108, 1)
	r.want("down down", "down again", "down again")
	device.Key(0x70051, 108, 0)
	for got := ""; got != "down up"; {
		if got = <-r.keys; got != "down again" && got != "down up" {
			t.Fatal(got)
		}
	}
	r.quiet()
	r.stop()
	r.want("closed")
}

// The remote sleeps with a button down, then comes back with another one, which woke it up.
func TestRemoteComesBack(t *testing.T) {
	r := startRig(t, nil)
	device := r.folder.Plug("event3", theRemote())
	device.Key(0x70028, 28, 1)
	r.want("enter down")
	device.Unplug()
	r.want("enter up")

	device = r.folder.Plug("event3", theRemote(), 103)
	r.want("up down")
	device.Key(0x70052, 103, 0)
	for got := ""; got != "up up"; {
		got = <-r.keys
	}
	// Home, not decided yet when the remote goes: nothing.
	device.Key(0x7004A, 102, 1)
	time.Sleep(50 * time.Millisecond)
	device.Unplug()
	r.quiet()

	// Without its numbers, but BlueZ knows its address.
	info := theRemote()
	info.ID.Vendor, info.ID.Product, info.Unique = 0, 0, "aa:bb"
	r.folder.Plug("event4", info).Key(0x70028, 28, 1)
	r.want("enter down")
	r.stop()
	r.want("enter up", "closed") // nothing stays down
}

func TestLostEvents(t *testing.T) {
	r := startRig(t, nil)
	device := r.folder.Plug("event0", theRemote())
	device.Key(0x70028, 28, 1)
	r.want("enter down")
	device.Hold() // released meanwhile
	device.Write(evdev.AppendFrame(evdev.Append(nil, evdev.Event{Code: 3})))
	r.want("enter up")
	r.stop()
}

func TestDiagnose(t *testing.T) {
	r := startRig(t, func(r *rig) {
		r.b.diagnose, r.b.presses, r.b.out = newDiagnosis(), 2, &r.out
	})
	device := r.folder.Plug("event0", theRemote())
	device.Key(0x700A5, 240, 1)
	device.Key(0x700A5, 240, 0)
	for range 2 {
		device.Key(0x70028, 28, 1)
		device.Key(0x70028, 28, 0)
	}
	if err := <-r.done; err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"unknown key: usage 0x700A5, code 240", "  2  ok ", "usage 0x70028, code 28"} {
		if !strings.Contains(r.out.String(), want) {
			t.Errorf("no %q in:\n%s", want, r.out.String())
		}
	}
}

func TestNoKeyboard(t *testing.T) {
	refused := errors.New("refused")
	r := startRig(t, func(r *rig) { r.b.typing = func() (typist, error) { return nil, refused } })
	if err := <-r.done; !errors.Is(err, refused) {
		t.Error(err)
	}
}

func TestStatus(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	var out strings.Builder
	if err := status(&out, t.TempDir()); err != nil || !strings.Contains(out.String(), "not connected") || !strings.Contains(out.String(), "0 of 0") {
		t.Errorf("%v\n%s", err, out.String())
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	log := slog.New(slog.DiscardHandler)
	if err := os.Mkdir(dir+"/TiviLauncher", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir+"/TiviLauncher/bridge.json", []byte(`{"version":1,"mapping":{"ok":"space"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := loadConfig("", log); err != nil || cfg.Remote.Mapping[remote.ButtonOK] != remote.KeySpace {
		t.Error(cfg, err)
	}
	if _, err := loadConfig(dir+"/none.json", log); err == nil {
		t.Error("a missing file was accepted though asked for")
	}
}
