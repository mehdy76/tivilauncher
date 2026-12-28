package gamepad

import (
	"context"
	"fmt"
	"math"
	"sync"

	"tivilauncher/internal/evdev"
)

// Codes of linux/input-event-codes.h. The drivers of Xbox controllers name the
// buttons by their letter, so X is not where the kernel says "west".
const (
	buttonA      = 0x130 // BTN_SOUTH, also BTN_GAMEPAD: every controller has it
	buttonB      = 0x131 // BTN_EAST
	buttonNorth  = 0x133 // also BTN_X
	buttonWest   = 0x134 // also BTN_Y
	buttonLB     = 0x136 // BTN_TL
	buttonRB     = 0x137 // BTN_TR
	buttonLT     = 0x138 // BTN_TL2
	buttonRT     = 0x139 // BTN_TR2
	buttonSelect = 0x13A
	buttonStart  = 0x13B
	buttonUp     = 0x220 // BTN_DPAD_UP, then down, left and right
	buttonDown   = 0x221
	buttonLeft   = 0x222
	buttonRight  = 0x223

	axisX     = 0x00
	axisY     = 0x01
	axisZ     = 0x02
	axisRX    = 0x03
	axisRY    = 0x04
	axisRZ    = 0x05
	axisGas   = 0x09
	axisBrake = 0x0A
	axisHatX  = 0x10
	axisHatY  = 0x11
)

// Makers whose drivers name the buttons by their place instead.
const (
	vendorSony     = 0x054C
	vendorNintendo = 0x057E
)

var linuxButtons = map[uint16]uint16{
	buttonA: padA, buttonB: padB, buttonNorth: padX, buttonWest: padY,
	buttonLB: padLB, buttonRB: padRB, buttonSelect: padBack, buttonStart: padStart,
	buttonUp: padUp, buttonDown: padDown, buttonLeft: padLeft, buttonRight: padRight,
}

// layout tells which axes are the right stick and the triggers.
type layout struct{ rightX, rightY, leftTrigger, rightTrigger uint16 }

// pad turns the events of a controller into what XInput would report.
type pad struct {
	info   evdev.Info
	layout layout
	down   map[uint16]bool
	axes   map[uint16]int32
	packet uint32
}

func newPad(info evdev.Info) *pad {
	p := &pad{info: info, layout: layout{axisRX, axisRY, axisZ, axisRZ}, down: map[uint16]bool{}, axes: map[uint16]int32{}}
	if _, ok := info.Axes[axisGas]; ok { // Xbox, over Bluetooth
		p.layout = layout{axisZ, axisRZ, axisBrake, axisGas}
	}
	for axis, r := range info.Axes {
		p.axes[axis] = r.Value
	}
	return p
}

// isPad also leaves out the motion sensors and the touchpads that some controllers have.
func isPad(info evdev.Info) bool {
	_, x := info.Axes[axisX]
	return x && info.Keys.Has(buttonA)
}

func (p *pad) take(events []evdev.Event) {
	for _, e := range events {
		switch e.Type {
		case evdev.TypeKey:
			p.down[e.Code] = e.Value != evdev.Released
		case evdev.TypeAbs:
			p.axes[e.Code] = e.Value
		}
	}
	p.packet++
}

// hold replaces what was thought to be down.
func (p *pad) hold(held evdev.Codes) {
	clear(p.down)
	for code := range linuxButtons {
		p.down[code] = held.Has(code)
	}
	p.down[buttonLT], p.down[buttonRT] = held.Has(buttonLT), held.Has(buttonRT)
	p.packet++
}

func (p *pad) state() state {
	s := state{
		packet: p.packet,
		leftX:  p.stick(axisX, false), leftY: p.stick(axisY, true),
		rightX: p.stick(p.layout.rightX, false), rightY: p.stick(p.layout.rightY, true),
		leftTrigger:  p.trigger(p.layout.leftTrigger, buttonLT),
		rightTrigger: p.trigger(p.layout.rightTrigger, buttonRT),
	}
	for code, bit := range linuxButtons {
		if !p.down[code] {
			continue
		}
		if p.info.ID.Vendor == vendorSony || p.info.ID.Vendor == vendorNintendo {
			switch code {
			case buttonNorth:
				bit = padY
			case buttonWest:
				bit = padX
			}
		}
		s.buttons |= bit
	}
	hat := func(axis uint16, less, more uint16) {
		switch v := p.axes[axis]; {
		case v < 0:
			s.buttons |= less
		case v > 0:
			s.buttons |= more
		}
	}
	hat(axisHatX, padLeft, padRight)
	hat(axisHatY, padUp, padDown)
	return s
}

// part tells where an axis is, from 0 to 1.
func (p *pad) part(axis uint16) (float64, bool) {
	r, ok := p.info.Axes[axis]
	if !ok || r.Max <= r.Min {
		return 0, false
	}
	return min(max((float64(p.axes[axis])-float64(r.Min))/(float64(r.Max)-float64(r.Min)), 0), 1), true
}

// stick gives a position as XInput does. Linux counts downwards.
func (p *pad) stick(axis uint16, vertical bool) int16 {
	v, ok := p.part(axis)
	if !ok {
		return 0
	}
	if vertical {
		v = 1 - v
	}
	return int16(math.Floor(v*math.MaxUint16) + math.MinInt16)
}

// trigger is all or nothing for a controller that only has a button there.
func (p *pad) trigger(axis, button uint16) uint8 {
	if v, ok := p.part(axis); ok {
		return uint8(v * math.MaxUint8)
	}
	if p.down[button] {
		return math.MaxUint8
	}
	return 0
}

// pads are the controllers that are there, in the slots of XInput.
type pads struct {
	mu    sync.Mutex
	slots [slots]*pad
}

func (p *pads) take(d *evdev.Device) *evdev.Handler {
	if !isPad(d.Info) {
		return nil
	}
	c := newPad(d.Info)
	if held, err := d.Held(); err == nil {
		c.hold(held)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for slot := range p.slots {
		if p.slots[slot] != nil {
			continue
		}
		p.slots[slot] = c
		return &evdev.Handler{
			Frame: func(f evdev.Frame) { p.frame(c, d, f) },
			Lost: func() {
				p.mu.Lock()
				defer p.mu.Unlock()
				p.slots[slot] = nil
			},
		}
	}
	return nil // XInput has no room for a fifth one either
}

func (p *pads) frame(c *pad, d *evdev.Device, f evdev.Frame) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !f.Dropped {
		c.take(f.Events)
		return
	}
	if d.Refresh() == nil {
		for axis, r := range d.Axes {
			c.axes[axis] = r.Value
		}
	}
	if held, err := d.Held(); err == nil {
		c.hold(held)
	}
}

func (p *pads) read(slot int) (state, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.slots[slot] == nil {
		return state{}, false
	}
	return p.slots[slot].state(), true
}

// Watch reports what the controllers do until ctx ends, whichever window has
// the focus. The handler runs on a single goroutine of the watcher, one event at
// a time, and holds the reading up as long as it runs.
func Watch(ctx context.Context, handler func(Event)) (*Watcher, error) {
	return follow(ctx, evdev.Options{}, handler)
}

func follow(ctx context.Context, options evdev.Options, handler func(Event)) (*Watcher, error) {
	found := &pads{}
	options.Take = found.take
	follower, err := evdev.Follow(options)
	if err != nil {
		return nil, fmt.Errorf("controllers: %w", err)
	}
	context.AfterFunc(ctx, func() { _ = follower.Stop() })
	return watch(ctx, found.read, handler), nil
}
