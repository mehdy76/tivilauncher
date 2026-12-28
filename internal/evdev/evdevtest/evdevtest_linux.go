// Package evdevtest makes input devices of pipes, for the tests.
package evdevtest

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/evdev"
)

// Folder stands for /dev/input.
type Folder struct {
	t      *testing.T
	Dir    string
	pipes  string
	mu     sync.Mutex
	opened map[string]*Device // by path
}

// Device is one end of a pipe; the program tested reads the other one.
type Device struct {
	t      *testing.T
	path   string
	pipe   *os.File
	info   evdev.Info
	mu     sync.Mutex
	held   evdev.Codes
	closed bool
}

// New makes an empty folder.
func New(t *testing.T) *Folder {
	t.Helper()
	return &Folder{t: t, Dir: t.TempDir(), pipes: t.TempDir(), opened: map[string]*Device{}}
}

// Open is for evdev.Options.
func (f *Folder) Open(path string) (*evdev.Device, error) {
	f.mu.Lock()
	d := f.opened[path]
	f.mu.Unlock()
	if d == nil {
		return nil, errors.New("unknown device")
	}
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	info := d.info
	info.Path = path
	return evdev.NewFake(os.NewFile(uintptr(fd), path), info, func() evdev.Codes {
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.held
	}), nil
}

// Plug adds a device, such as event3, with some keys held.
func (f *Folder) Plug(name string, info evdev.Info, held ...uint16) *Device {
	f.t.Helper()
	made := filepath.Join(f.pipes, name)
	_ = os.Remove(made)
	if err := unix.Mkfifo(made, 0o600); err != nil {
		f.t.Fatal(err)
	}
	pipe, err := os.OpenFile(made, os.O_RDWR, 0) // both ways: it does not wait for a reader
	if err != nil {
		f.t.Fatal(err)
	}
	d := &Device{t: f.t, path: filepath.Join(f.Dir, name), pipe: pipe, info: info, held: evdev.CodesOf(held...)}
	f.t.Cleanup(d.close)
	f.mu.Lock()
	f.opened[d.path] = d
	f.mu.Unlock()
	// It shows once there is somebody to write to it, or its reader would find its end.
	if err := os.Link(made, d.path); err != nil {
		f.t.Fatal(err)
	}
	return d
}

func (d *Device) close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.closed {
		d.closed = true
		_ = d.pipe.Close()
	}
}

// Unplug removes the device, as when the remote sleeps.
func (d *Device) Unplug() {
	d.close()
	if err := os.Remove(d.path); err != nil {
		d.t.Error(err)
	}
}

// Hold changes the keys that the device says are down when asked.
func (d *Device) Hold(codes ...uint16) {
	d.mu.Lock()
	d.held = evdev.CodesOf(codes...)
	d.mu.Unlock()
}

// Write sends bytes as they are.
func (d *Device) Write(data []byte) {
	d.t.Helper()
	if _, err := d.pipe.Write(data); err != nil {
		d.t.Fatal(err)
	}
}

// Send sends one frame, timed now.
func (d *Device) Send(events ...evdev.Event) {
	d.t.Helper()
	for i := range events {
		events[i].Time = evdev.Now()
	}
	d.Write(evdev.AppendFrame(nil, events...))
}

// Key sends a key as a HID keyboard does: its usage, then its code.
func (d *Device) Key(usage uint32, code uint16, value int32) {
	d.t.Helper()
	d.Send(evdev.Event{Type: evdev.TypeMisc, Code: evdev.MiscScan, Value: int32(usage)},
		evdev.Event{Type: evdev.TypeKey, Code: code, Value: value})
}
