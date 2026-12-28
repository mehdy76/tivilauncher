package evdev

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

// Handler receives what one device does, on a goroutine of that device.
type Handler struct {
	Frame func(Frame)
	Lost  func() // if set, called last, also when the Follower stops
}

// Options tell a Follower what to do.
type Options struct {
	// Take is asked once about each device that comes, and returns nil to leave it.
	// It may grab it.
	Take func(*Device) *Handler

	Dir  string                             // Dir if empty
	Open func(path string) (*Device, error) // Open if nil: the tests give pipes
}

// Follower reads the devices that are there, and those that come later.
type Follower struct {
	options Options
	notify  *os.File
	done    chan struct{}
	err     error // set before done is closed

	mu      sync.Mutex
	stopped bool
	devices map[string]*Device
	readers sync.WaitGroup
}

// Follow starts a Follower. It fails if the system has no input device at all, not if
// none can be read: the rights may come later.
func Follow(options Options) (*Follower, error) {
	if options.Dir == "" {
		options.Dir = Dir
	}
	if options.Open == nil {
		options.Open = Open
	}
	fd, err := unix.InotifyInit1(unix.IN_NONBLOCK | unix.IN_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("watch %s: %w", options.Dir, err)
	}
	f := &Follower{
		options: options, notify: os.NewFile(uintptr(fd), "inotify"),
		done: make(chan struct{}), devices: map[string]*Device{},
	}
	// A device is made for root, then udev opens it to the session, which counts as a
	// change of its attributes.
	if _, err := unix.InotifyAddWatch(fd, options.Dir, unix.IN_CREATE|unix.IN_ATTRIB|unix.IN_DELETE|unix.IN_ONLYDIR); err != nil {
		_ = f.notify.Close()
		return nil, fmt.Errorf("watch %s: %w", options.Dir, err)
	}
	go f.run()
	return f, nil
}

// Done is closed when the Follower ends, whether through Stop or on its own.
func (f *Follower) Done() <-chan struct{} { return f.done }

// Err returns why the Follower ended by itself. Call it after Done is closed.
func (f *Follower) Err() error { return f.err }

// Stop closes the devices and waits for the last call of the handlers. Do not call it
// from one of them.
func (f *Follower) Stop() error {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
	_ = f.notify.Close()
	<-f.done
	return nil
}

func (f *Follower) run() {
	defer close(f.done)
	err := f.watch()
	f.mu.Lock()
	if !f.stopped {
		f.err = err
	}
	f.stopped = true
	for _, d := range f.devices {
		d.Close()
	}
	f.mu.Unlock()
	_ = f.notify.Close()
	f.readers.Wait()
}

func (f *Follower) watch() error {
	f.scan() // after the watch began, so that none is missed
	buffer := make([]byte, 16*(unix.SizeofInotifyEvent+unix.NAME_MAX+1))
	for {
		n, err := f.notify.Read(buffer)
		if err != nil {
			return err
		}
		for data := buffer[:n]; len(data) >= unix.SizeofInotifyEvent; {
			mask := binary.LittleEndian.Uint32(data[4:])
			length := int(binary.LittleEndian.Uint32(data[12:]))
			data = data[unix.SizeofInotifyEvent:]
			name, _, _ := bytes.Cut(data[:length], []byte{0})
			data = data[length:]
			switch path := filepath.Join(f.options.Dir, string(name)); {
			case mask&unix.IN_IGNORED != 0:
				return errors.New("the folder of the devices is gone")
			case mask&unix.IN_Q_OVERFLOW != 0:
				f.scan()
			case !isEvent(string(name)):
			case mask&unix.IN_DELETE != 0:
				f.forget(path)
			default:
				f.add(path)
			}
		}
	}
}

func isEvent(name string) bool { return strings.HasPrefix(name, "event") }

func (f *Follower) scan() {
	entries, _ := os.ReadDir(f.options.Dir)
	for _, entry := range entries {
		if isEvent(entry.Name()) {
			f.add(filepath.Join(f.options.Dir, entry.Name()))
		}
	}
}

// add does nothing with a device that cannot be opened: its attributes change when it
// can be.
func (f *Follower) add(path string) {
	f.mu.Lock()
	known := f.stopped || f.devices[path] != nil
	f.mu.Unlock()
	if known {
		return
	}
	d, err := f.options.Open(path)
	if err != nil {
		return
	}
	handler := f.options.Take(d)
	if handler == nil {
		d.Close()
		return
	}
	// Once started even when stopping, for Lost to be called.
	f.mu.Lock()
	f.devices[path] = d
	f.readers.Add(1)
	if f.stopped {
		d.Close()
	}
	f.mu.Unlock()
	go f.read(path, d, handler)
}

func (f *Follower) read(path string, d *Device, handler *Handler) {
	defer f.readers.Done()
	for {
		frame, err := d.Next()
		if err != nil {
			break
		}
		handler.Frame(frame)
	}
	f.mu.Lock()
	if f.devices[path] == d {
		delete(f.devices, path)
	}
	f.mu.Unlock()
	d.Close()
	if handler.Lost != nil {
		handler.Lost()
	}
}

// forget makes room at once for another device of the same name.
func (f *Follower) forget(path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d := f.devices[path]; d != nil {
		d.Close()
		delete(f.devices, path)
	}
}
