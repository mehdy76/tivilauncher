package gamepad

import (
	"context"
	"testing"
	"time"

	"tivilauncher/internal/evdev"
	"tivilauncher/internal/evdev/evdevtest"
)

func key(code uint16, value int32) evdev.Event {
	return evdev.Event{Type: evdev.TypeKey, Code: code, Value: value}
}

func axis(code uint16, value int32) evdev.Event {
	return evdev.Event{Type: evdev.TypeAbs, Code: code, Value: value}
}

var (
	full = evdev.Range{Min: -32768, Max: 32767}
	hat  = evdev.Range{Min: -1, Max: 1}
	// As the driver xpad describes a controller with a cable.
	wired = evdev.Info{Name: "Microsoft X-Box 360 pad", ID: evdev.ID{Bus: 3, Vendor: 0x045E, Product: 0x028E},
		Keys: evdev.CodesOf(buttonA, buttonB, buttonNorth, buttonWest),
		Axes: map[uint16]evdev.Range{axisX: full, axisY: full, axisRX: full, axisRY: full,
			axisZ: {Max: 255}, axisRZ: {Max: 1023}, axisHatX: hat, axisHatY: hat}}
	// The same one over Bluetooth: other axes, counted from 0.
	wireless = evdev.Info{Name: "Xbox Wireless Controller", ID: evdev.ID{Bus: evdev.BusBluetooth, Vendor: 0x045E, Product: 0x0B13},
		Keys: evdev.CodesOf(buttonA),
		Axes: map[uint16]evdev.Range{axisX: {Value: 32768, Max: 65535}, axisY: {Value: 32768, Max: 65535},
			axisZ: {Value: 32768, Max: 65535}, axisRZ: {Value: 32768, Max: 65535},
			axisBrake: {Max: 1023}, axisGas: {Max: 1023}, axisHatX: hat, axisHatY: hat}}
)

func TestPadState(t *testing.T) {
	sony := wired
	sony.ID.Vendor = vendorSony
	simple := wired
	simple.Axes = map[uint16]evdev.Range{axisX: full, axisY: full}
	for name, c := range map[string]struct {
		info   evdev.Info
		events []evdev.Event
		want   state
	}{
		"at rest":            {wired, nil, state{}},
		"letters":            {wired, []evdev.Event{key(buttonA, 1), key(buttonNorth, 1), key(buttonLB, 1), key(buttonStart, 1)}, state{buttons: padA | padX | padLB | padStart}},
		"released":           {wired, []evdev.Event{key(buttonA, 1), key(buttonA, 0), key(buttonWest, 1)}, state{buttons: padY}},
		"places":             {sony, []evdev.Event{key(buttonNorth, 1)}, state{buttons: padY}},
		"cross":              {wired, []evdev.Event{axis(axisHatX, 1), axis(axisHatY, -1)}, state{buttons: padUp | padRight}},
		"cross of buttons":   {simple, []evdev.Event{key(buttonDown, 1)}, state{buttons: padDown}},
		"up and left":        {wired, []evdev.Event{axis(axisY, -32768), axis(axisX, -32768)}, state{leftX: -32768, leftY: 32767}},
		"right stick":        {wired, []evdev.Event{axis(axisRX, 32767), axis(axisRY, 32767)}, state{rightX: 32767, rightY: -32768}},
		"triggers":           {wired, []evdev.Event{axis(axisZ, 255), axis(axisRZ, 512)}, state{leftTrigger: 255, rightTrigger: 127}},
		"triggers, buttons":  {simple, []evdev.Event{key(buttonRT, 1)}, state{rightTrigger: 255}},
		"wireless stick":     {wireless, []evdev.Event{axis(axisZ, 65535), axis(axisX, 0)}, state{leftX: -32768, rightX: 32767}},
		"wireless triggers":  {wireless, []evdev.Event{axis(axisGas, 1023), axis(axisBrake, 300)}, state{leftTrigger: 74, rightTrigger: 255}},
		"out of its bounds":  {wired, []evdev.Event{axis(axisZ, 4000)}, state{leftTrigger: 255}},
		"unknown and motion": {wired, []evdev.Event{key(0x13C, 1), axis(0x28, 9)}, state{}},
	} {
		p := newPad(c.info)
		p.take(c.events)
		got := p.state()
		got.packet = 0
		// The middle of an even number of steps is not exactly 0.
		for _, v := range []*int16{&got.leftX, &got.leftY, &got.rightX, &got.rightY} {
			if *v >= -1 && *v <= 1 {
				*v = 0
			}
		}
		if got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestIsPad(t *testing.T) {
	if !isPad(wired) || !isPad(wireless) {
		t.Error("controller refused")
	}
	if isPad(evdev.Info{Keys: evdev.CodesOf(28)}) || isPad(evdev.Info{Axes: wired.Axes}) {
		t.Error("a keyboard or a motion sensor taken for a controller")
	}
}

func TestWatch(t *testing.T) {
	folder := evdevtest.New(t)
	folder.Plug("event0", evdev.Info{Name: "keyboard", Keys: evdev.CodesOf(28)})
	pad := folder.Plug("event1", wired, buttonB) // held already: ignored
	got := make(chan Event, 64)
	ctx, cancel := context.WithCancel(t.Context())
	w, err := follow(ctx, evdev.Options{Dir: folder.Dir, Open: folder.Open}, func(e Event) {
		if e.Kind != Repeat {
			got <- e
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	want := func(kind Kind, button Button) {
		t.Helper()
		select {
		case e := <-got:
			if e.Kind != kind || e.Button != button {
				t.Fatalf("%v, want %v %v", e, kind, button)
			}
		case <-time.After(2 * probeInterval):
			t.Fatalf("no %v %v", kind, button)
		}
	}
	want(Connected, None)
	time.Sleep(5 * pollInterval) // B was read
	pad.Send(key(buttonA, 1))
	want(Press, A)
	pad.Send(key(buttonA, 0), key(buttonB, 0))
	want(Release, A)
	pad.Send(key(buttonB, 1))
	want(Press, B)

	// Lost events: the controller is asked again.
	pad.Hold(buttonLB)
	pad.Write(evdev.AppendFrame(evdev.Append(nil, evdev.Event{Code: 3})))
	want(Release, B)
	want(Press, LB)
	pad.Unplug()
	want(Disconnected, None)
	want(Release, LB)
	cancel()
	w.Wait()
}
