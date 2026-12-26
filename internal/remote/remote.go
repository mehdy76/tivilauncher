// Package remote decodes the raw Bluetooth reports of a Xiaomi BLE remote and
// turns them into keystrokes, while filtering out the wrong "ghost" keystrokes
// that the Windows driver emits for some of its buttons.
//
// The package never reads the clock: times are durations since an arbitrary
// monotonic origin, chosen by the caller.
package remote

import (
	"fmt"
	"slices"
)

// Button is a physical button of the remote.
type Button uint8

// ButtonNone is reported when the pressed button is released.
const (
	ButtonNone Button = iota
	ButtonOK
	ButtonMic
	ButtonHome
	ButtonRight
	ButtonLeft
	ButtonDown
	ButtonUp
	ButtonPower
	ButtonVolumeUp
	ButtonVolumeDown
	ButtonBack

	buttonCount
)

var buttonNames = [buttonCount]string{
	"none", "ok", "mic", "home", "right", "left", "down", "up",
	"power", "volume-up", "volume-down", "back",
}

func (b Button) String() string {
	if b < buttonCount {
		return buttonNames[b]
	}
	return fmt.Sprintf("button(%d)", uint8(b))
}

// AllButtons returns every real button, ButtonNone excluded.
func AllButtons() []Button {
	all := make([]Button, 0, buttonCount-1)
	for b := ButtonNone + 1; b < buttonCount; b++ {
		all = append(all, b)
	}
	return all
}

// ParseButton is the inverse of Button.String, ButtonNone excluded.
func ParseButton(name string) (Button, error) {
	for _, b := range AllButtons() {
		if b.String() == name {
			return b, nil
		}
	}
	return ButtonNone, fmt.Errorf("unknown button %q", name)
}

// CausesGhost reports whether Windows emits a wrong key for this button.
func (b Button) CausesGhost() bool {
	for _, source := range ghostSources {
		if source.button == b {
			return true
		}
	}
	return false
}

// repeats reports whether holding the button auto-repeats its key.
func (b Button) repeats() bool {
	switch b {
	case ButtonRight, ButtonLeft, ButtonDown, ButtonUp, ButtonVolumeUp, ButtonVolumeDown:
		return true
	}
	return false
}

// Key is a Windows virtual-key code.
type Key uint16

// Virtual-key codes a button can be mapped to, plus those of the ghost filter.
const (
	KeyNone           Key = 0
	KeyBackspace      Key = 0x08
	KeyEnter          Key = 0x0D
	KeyEscape         Key = 0x1B
	KeySpace          Key = 0x20
	KeyLeft           Key = 0x25
	KeyUp             Key = 0x26
	KeyRight          Key = 0x27
	KeyDown           Key = 0x28
	KeyApps           Key = 0x5D
	KeyF20            Key = 0x83
	KeyF21            Key = 0x84
	KeyF22            Key = 0x85
	KeyF23            Key = 0x86
	KeyF24            Key = 0x87
	KeyBrowserBack    Key = 0xA6
	KeyVolumeDown     Key = 0xAE
	KeyVolumeUp       Key = 0xAF
	KeyMediaPlayPause Key = 0xB3
)

var keyNames = map[Key]string{
	KeyNone: "none", KeyBackspace: "backspace", KeyEnter: "enter", KeyEscape: "escape",
	KeySpace: "space", KeyLeft: "left", KeyUp: "up", KeyRight: "right", KeyDown: "down",
	KeyApps: "apps", KeyF20: "f20", KeyF21: "f21", KeyF22: "f22", KeyF23: "f23", KeyF24: "f24",
	KeyBrowserBack: "browser-back", KeyVolumeDown: "volume-down", KeyVolumeUp: "volume-up",
	KeyMediaPlayPause: "media-play-pause",
}

func (k Key) String() string {
	if name, ok := keyNames[k]; ok {
		return name
	}
	return fmt.Sprintf("vk(0x%02X)", uint16(k))
}

// ParseKey is the inverse of Key.String for the named keys.
func ParseKey(name string) (Key, error) {
	for key, n := range keyNames {
		if n == name {
			return key, nil
		}
	}
	return KeyNone, fmt.Errorf("unknown key %q", name)
}

// AllKeys returns every named key, KeyNone excluded.
func AllKeys() []Key {
	all := make([]Key, 0, len(keyNames)-1)
	for key := range keyNames {
		if key != KeyNone {
			all = append(all, key)
		}
	}
	slices.Sort(all)
	return all
}

// Report is one decoded notification of the remote.
type Report struct {
	Handle uint16
	Button Button
}
