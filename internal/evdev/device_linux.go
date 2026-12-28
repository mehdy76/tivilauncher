package evdev

import (
	"bytes"
	"fmt"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Dir holds the devices, named event0, event1...
const Dir = "/dev/input"

// Requests of linux/input.h.
const (
	getID      = 0x80084502 // EVIOCGID
	getName    = 0x06       // EVIOCGNAME, to complete with a length
	getUnique  = 0x08       // EVIOCGUNIQ
	getHeld    = 0x18       // EVIOCGKEY
	getBits    = 0x20       // EVIOCGBIT, plus the type of event
	getAxis    = 0x80184540 // EVIOCGABS, plus the axis
	setGrab    = 0x40044590 // EVIOCGRAB
	setClock   = 0x400445A0 // EVIOCSCLOCKID
	lengthRead = 0x80004500 // _IOC(_IOC_READ, 'E', 0, 0)
	axes       = 0x40       // ABS_CNT
)

// Now is the clock of the events: the time since the start of the system, without
// the time spent asleep.
func Now() time.Duration {
	var t unix.Timespec
	_ = unix.ClockGettime(unix.CLOCK_MONOTONIC, &t) // cannot fail for this clock
	return time.Duration(t.Nano())
}

// Info tells what a device is.
type Info struct {
	Path   string
	Name   string
	Unique string // the address of a Bluetooth device, in lower case
	ID     ID
	Keys   Codes // that it has
	Axes   map[uint16]Range
}

// Device is an open input device.
type Device struct {
	Info
	file *os.File
	read reader
	fake func() Codes // for a pipe, which cannot be asked anything: the keys held
}

// NewFake makes a device of a pipe, for the tests. held gives its keys that are down.
func NewFake(pipe *os.File, info Info, held func() Codes) *Device {
	return &Device{Info: info, file: pipe, read: reader{from: pipe}, fake: held}
}

// Open opens a device for reading. Others still receive what it sends.
func Open(path string) (*Device, error) {
	// Not blocking: Go then waits by itself, and closing ends a read.
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	file := os.NewFile(uintptr(fd), path)
	d := &Device{Info: Info{Path: path}, file: file, read: reader{from: file}}
	if err := d.describe(); err != nil {
		d.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return d, nil
}

func (d *Device) describe() error {
	clock := int32(unix.CLOCK_MONOTONIC)
	if err := d.ask(setClock, unsafe.Pointer(&clock)); err != nil {
		return err
	}
	if err := d.ask(getID, unsafe.Pointer(&d.ID)); err != nil {
		return err
	}
	d.Name, d.Unique = d.text(getName), d.text(getUnique)
	d.Keys = make(Codes, keyBytes)
	if err := d.fill(getBits+TypeKey, d.Keys); err != nil {
		return err
	}
	present := make(Codes, axes/8)
	if err := d.fill(getBits+TypeAbs, present); err != nil {
		return err
	}
	d.Axes = map[uint16]Range{}
	for axis := range uint16(axes) {
		if !present.Has(axis) {
			continue
		}
		var info [6]int32 // struct input_absinfo: value, minimum, maximum...
		if err := d.ask(getAxis+uint32(axis), unsafe.Pointer(&info)); err != nil {
			return err
		}
		d.Axes[axis] = Range{Value: info[0], Min: info[1], Max: info[2]}
	}
	return nil
}

// text is empty if the device does not say.
func (d *Device) text(request uint32) string {
	data := make([]byte, 256)
	if d.fill(request, data) != nil {
		return ""
	}
	text, _, _ := bytes.Cut(data, []byte{0})
	return string(text)
}

// fill makes a request whose number holds the length of the answer.
func (d *Device) fill(request uint32, data []byte) error {
	return d.ask(lengthRead|uint32(len(data))<<16|request, unsafe.Pointer(&data[0]))
}

func (d *Device) ask(request uint32, argument unsafe.Pointer) error {
	return control(d.file, request, uintptr(argument))
}

// control calls ioctl without making the file blocking, as File.Fd may.
//
//go:uintptrescapes
func control(file *os.File, request uint32, argument uintptr) error {
	raw, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var failed unix.Errno
	if err := raw.Control(func(fd uintptr) {
		_, _, failed = unix.Syscall(unix.SYS_IOCTL, fd, uintptr(request), argument)
	}); err != nil {
		return err
	}
	if failed != 0 {
		return failed
	}
	return nil
}

// Grab keeps the events from everybody else, until the device is closed. The kernel
// closes it if the program crashes.
func (d *Device) Grab() error {
	if d.fake != nil {
		return nil
	}
	if err := control(d.file, setGrab, 1); err != nil {
		return fmt.Errorf("keep %s for itself: %w", d.Path, err)
	}
	return nil
}

// Held returns the keys that are down now.
func (d *Device) Held() (Codes, error) {
	if d.fake != nil {
		return d.fake(), nil
	}
	held := make(Codes, keyBytes)
	return held, d.fill(getHeld, held)
}

// Refresh asks for the position of each axis again.
func (d *Device) Refresh() error {
	if d.fake != nil {
		return nil
	}
	for axis, r := range d.Axes {
		var info [6]int32
		if err := d.ask(getAxis+uint32(axis), unsafe.Pointer(&info)); err != nil {
			return err
		}
		r.Value = info[0]
		d.Axes[axis] = r
	}
	return nil
}

// Next waits for what the device reports. It fails once the device is gone or closed.
func (d *Device) Next() (Frame, error) { return d.read.next() }

// Close gives the device back to the others.
func (d *Device) Close() { _ = d.file.Close() }
