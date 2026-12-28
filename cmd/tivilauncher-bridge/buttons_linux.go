package main

import (
	"tivilauncher/internal/evdev"
	"tivilauncher/internal/remote"
)

// button is what Linux makes of a button of the remote.
type button struct {
	usage  int32  // HID page 07, and the code that the remote sends
	code   uint16 // key of linux/input-event-codes.h
	button remote.Button
}

// buttons is the ONLY place to correct if the remote does something else on Linux:
// "tivilauncher-bridge --diagnose" prints both numbers of any key it receives.
//
// The codes sent were measured, see testdata/xiaomi-32b2.json. That Linux gives them as
// they are is DEDUCED, from the HID descriptor of the remote (a range of keys from 28 to
// FE, whose start Windows ignores) and from the table hid_keyboard of the kernel: nobody
// has tried this remote on Linux yet.
var buttons = [...]button{
	{0x70028, 28, remote.ButtonOK},          // KEY_ENTER
	{0x7003E, 63, remote.ButtonMic},         // KEY_F5
	{0x7004A, 102, remote.ButtonHome},       // KEY_HOME
	{0x7004F, 106, remote.ButtonRight},      // KEY_RIGHT
	{0x70050, 105, remote.ButtonLeft},       // KEY_LEFT
	{0x70051, 108, remote.ButtonDown},       // KEY_DOWN
	{0x70052, 103, remote.ButtonUp},         // KEY_UP
	{0x70066, 116, remote.ButtonPower},      // KEY_POWER
	{0x70080, 115, remote.ButtonVolumeUp},   // KEY_VOLUMEUP
	{0x70081, 114, remote.ButtonVolumeDown}, // KEY_VOLUMEDOWN
	{0x700F1, 158, remote.ButtonBack},       // KEY_BACK
}

// buttonOf prefers the usage: a table of udev may change the key, not the usage.
func buttonOf(usage int32, code uint16) remote.Button {
	for _, b := range buttons {
		if usage != 0 && usage == b.usage {
			return b.button
		}
	}
	for _, b := range buttons {
		if code == b.code {
			return b.button
		}
	}
	return remote.ButtonNone
}

// press is a change of the remote. Button is ButtonNone when nothing is held any more,
// and for a key that is not in the table, which only a diagnosis wants.
type press struct {
	timedReport
	usage   int32
	code    uint16
	unknown bool
	lost    bool // the remote is gone
}

// decoder follows one device. The remote says one key at a time.
type decoder struct {
	held uint16 // key of the button down, 0 if none
}

// frame returns what changed, if anything did.
func (d *decoder) frame(events []evdev.Event) []press {
	var out []press
	var usage int32
	for _, e := range events {
		switch {
		case e.Type == evdev.TypeMisc && e.Code == evdev.MiscScan:
			usage = e.Value
		case e.Type != evdev.TypeKey:
		case e.Value == evdev.Pressed:
			p := press{usage: usage, code: e.Code}
			p.Button, p.at = buttonOf(usage, e.Code), e.Time
			p.unknown = p.Button == remote.ButtonNone
			if !p.unknown {
				d.held = e.Code
			}
			out = append(out, p)
			usage = 0
		case e.Value == evdev.Released:
			// Not of the button before, when a report goes from one to another.
			if e.Code == d.held {
				d.held = 0
				p := press{usage: usage, code: e.Code}
				p.at = e.Time
				out = append(out, p)
			}
			usage = 0
		}
	}
	return out
}

// state starts again from the keys that are down now: at the start, the button that
// woke the remote up may be, and nobody will say so again.
func (d *decoder) state(held evdev.Codes) press {
	d.held = 0
	p := press{}
	p.at = evdev.Now()
	for _, b := range buttons {
		if held.Has(b.code) {
			d.held = b.code
			p.usage, p.code, p.Button = b.usage, b.code, b.button
			break
		}
	}
	return p
}
