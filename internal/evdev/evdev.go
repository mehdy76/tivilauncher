// Package evdev reads the input devices of Linux, and makes a keyboard of its own
// through uinput.
package evdev

import (
	"encoding/binary"
	"errors"
	"io"
	"time"
)

// Types of events, from linux/input-event-codes.h.
const (
	TypeSyn  = 0x00
	TypeKey  = 0x01
	TypeAbs  = 0x03
	TypeMisc = 0x04

	synReport  = 0
	synDropped = 3

	// MiscScan comes before a key: what the device itself calls it. For a HID
	// device, its usage.
	MiscScan = 0x04
)

// Values of a key event.
const (
	Released = 0
	Pressed  = 1
	Repeated = 2 // by the kernel, or by whoever made the keyboard
)

const (
	eventSize = 24   // of struct input_event on 64-bit systems
	maxFrame  = 1024 // events; a real one has a few
)

// Event is a struct input_event. Its time is on the clock of Now.
type Event struct {
	Time  time.Duration
	Type  uint16
	Code  uint16
	Value int32
}

// Frame is what a device reports at once.
type Frame struct {
	Events []Event // without the marks of their end
	// Dropped means that events were lost, because nobody read them in time: only
	// asking the device again tells its state.
	Dropped bool
}

// ID is a struct input_id.
type ID struct{ Bus, Vendor, Product, Version uint16 }

// Buses, from linux/input.h.
const (
	BusBluetooth = 0x05
	BusVirtual   = 0x06
)

// IsRemote recognises the Xiaomi remote 2717:32B2.
func (i ID) IsRemote() bool { return i.Vendor == 0x2717 && i.Product == 0x32B2 }

// Range is what an axis can say, and what it said when the device was opened.
type Range struct{ Value, Min, Max int32 }

// Codes is a set of codes, one bit for each, as the kernel gives it.
type Codes []byte

// Has reports whether a code is in the set.
func (c Codes) Has(code uint16) bool {
	return int(code/8) < len(c) && c[code/8]&(1<<(code%8)) != 0
}

// add is for a set long enough to hold the code.
func (c Codes) add(code uint16) { c[code/8] |= 1 << (code % 8) }

// CodesOf makes a set.
func CodesOf(codes ...uint16) Codes {
	set := make(Codes, keyBytes)
	for _, code := range codes {
		set.add(code)
	}
	return set
}

const keyBytes = 0x300 / 8 // KEY_CNT

// Append adds an event as the kernel writes it.
func Append(data []byte, e Event) []byte {
	data = binary.LittleEndian.AppendUint64(data, uint64(e.Time/time.Second))
	data = binary.LittleEndian.AppendUint64(data, uint64(e.Time%time.Second/time.Microsecond))
	data = binary.LittleEndian.AppendUint16(data, e.Type)
	data = binary.LittleEndian.AppendUint16(data, e.Code)
	return binary.LittleEndian.AppendUint32(data, uint32(e.Value))
}

// AppendFrame adds events and the mark of their end.
func AppendFrame(data []byte, events ...Event) []byte {
	for _, e := range events {
		data = Append(data, e)
	}
	return Append(data, Event{Type: TypeSyn, Code: synReport})
}

func parse(data []byte) Event {
	return Event{
		Time: time.Duration(binary.LittleEndian.Uint64(data))*time.Second +
			time.Duration(binary.LittleEndian.Uint64(data[8:]))*time.Microsecond,
		Type:  binary.LittleEndian.Uint16(data[16:]),
		Code:  binary.LittleEndian.Uint16(data[18:]),
		Value: int32(binary.LittleEndian.Uint32(data[20:])),
	}
}

// reader cuts what a device sends into frames.
type reader struct {
	from   io.Reader
	buffer [64 * eventSize]byte
	start  int // of what was not taken yet
	end    int
}

func (r *reader) event() (Event, error) {
	for r.end-r.start < eventSize {
		r.end = copy(r.buffer[:], r.buffer[r.start:r.end])
		r.start = 0
		n, err := r.from.Read(r.buffer[r.end:])
		r.end += n
		if n == 0 && err == nil {
			err = io.ErrNoProgress
		}
		if err != nil && r.end-r.start < eventSize {
			return Event{}, err
		}
	}
	e := parse(r.buffer[r.start:])
	r.start += eventSize
	return e, nil
}

var errFrame = errors.New("the device sends a frame without end")

func (r *reader) next() (Frame, error) {
	var f Frame
	for {
		e, err := r.event()
		switch {
		case err != nil:
			return Frame{}, err
		case e.Type == TypeSyn && e.Code == synReport:
			return f, nil
		case e.Type == TypeSyn && e.Code == synDropped:
			// What comes until the end of the frame is not whole either.
			f = Frame{Dropped: true}
		case e.Type == TypeSyn || f.Dropped:
		case len(f.Events) == maxFrame:
			return Frame{}, errFrame
		default:
			f.Events = append(f.Events, e)
		}
	}
}
