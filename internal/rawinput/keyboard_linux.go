package rawinput

import (
	"sync"

	"tivilauncher/internal/evdev"
)

// Listener follows the keyboards. Its methods Done, Err and Stop are those of Windows.
type Listener struct{ *evdev.Follower }

// WatchOrigins calls handler, one call at a time, with where each key pressed comes
// from, in any window. Which key it is stays here. A key made by a program shows only if
// it went through a keyboard of internal/evdev: XTEST goes to X11 alone.
func WatchOrigins(handler func(Origin)) (*Listener, error) {
	return watchOrigins(evdev.Options{}, handler)
}

func watchOrigins(options evdev.Options, handler func(Origin)) (*Listener, error) {
	var mu sync.Mutex // each device has a goroutine of its own
	options.Take = func(d *evdev.Device) *evdev.Handler {
		from := sourceOf(d.Info)
		if from == Unknown {
			return nil
		}
		return &evdev.Handler{Frame: func(f evdev.Frame) {
			if pressed(f.Events) {
				mu.Lock()
				defer mu.Unlock()
				handler(from)
			}
		}}
	}
	follower, err := evdev.Follow(options)
	if err != nil {
		return nil, err
	}
	return &Listener{follower}, nil
}

// sourceOf tells what the keys of a device are, Unknown for a device without keys that
// count. The remote only shows here while the bridge does not hold it.
func sourceOf(info evdev.Info) Origin {
	switch {
	case info.IsOurs():
		return Injected
	case info.ID.IsRemote():
		return Unknown
	}
	for code := range firstButton {
		if info.Keys.Has(code) && !silent(code) {
			return Typed
		}
	}
	return Unknown
}

// firstButton starts the buttons of mice, controllers and screens (BTN_MISC).
const firstButton uint16 = 0x100

func pressed(events []evdev.Event) bool {
	for _, e := range events {
		if e.Type == evdev.TypeKey && e.Value == evdev.Pressed && e.Code < firstButton && !silent(e.Code) {
			return true
		}
	}
	return false
}

// silent tells the keys that are pressed whatever the device in hand is. The numbers are
// those of linux/input-event-codes.h.
func silent(code uint16) bool {
	switch code {
	case 0, 240, // no key at all, unknown
		29, 97, 42, 54, 56, 100, 125, 126, // Ctrl, Shift, Alt, Super
		58, 69, 70, // the locks
		113, 114, 115, 248, // sound
		163, 164, 165, 166, // music
		116, 142, 143, // the buttons of the PC: power, sleep, wake up
		224, 225: // brightness
		return true
	}
	return false
}
