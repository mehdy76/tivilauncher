package rawinput

import (
	"encoding/binary"

	"tivilauncher/internal/keyboard"
)

const (
	typeKeyboard  = 1
	keyboardSize  = headerSize + 16
	keyIsReleased = 0x01 // RI_KEY_BREAK
)

// Origin is what a key comes from.
type Origin int

const (
	// Unknown is for the keys that say nothing: Shift, the volume, and the ghosts of
	// the remote.
	Unknown Origin = iota
	// Injected is a key that a program made: the bridge does for each button of the
	// remote, and the launcher for a phone.
	Injected
	// Typed is a key of a real keyboard.
	Typed
)

// WatchOrigins calls handler, on a thread of its own, with where each key pressed comes
// from, in any window. Which key it is stays here.
func WatchOrigins(handler func(Origin)) (*Listener, error) {
	return start(usagePageDesktop, usageKeyboard, func(input uintptr) {
		data, err := read(input)
		if err != nil {
			return
		}
		source, origin := originOf(data)
		if origin == Typed && isRemote(pathOf(source)) {
			return // the driver of Windows adds keys of its own to some buttons
		}
		if origin != Unknown {
			handler(origin)
		}
	})
}

// originOf reads a RAWINPUT structure.
func originOf(data []byte) (source uintptr, origin Origin) {
	if len(data) < keyboardSize || binary.LittleEndian.Uint32(data) != typeKeyboard {
		return 0, Unknown
	}
	source = uintptr(binary.LittleEndian.Uint64(data[8:]))
	flags := binary.LittleEndian.Uint16(data[headerSize+2:])
	key := binary.LittleEndian.Uint16(data[headerSize+6:])
	extra := binary.LittleEndian.Uint32(data[headerSize+12:])
	switch {
	case flags&keyIsReleased != 0 || silent(key):
		return source, Unknown
	case source != 0 || extra == keyboard.Replayed:
		return source, Typed
	}
	return 0, Injected
}

// silent tells the keys that are pressed whatever the device in hand is.
func silent(key uint16) bool {
	return key >= 0x10 && key <= 0x12 || // Shift, Ctrl, Alt
		key == 0x14 || key == 0x90 || key == 0x91 || // the locks
		key == 0x5B || key == 0x5C || // Windows
		key >= 0xA0 && key <= 0xA5 || // Shift, Ctrl, Alt again
		key >= 0xAD && key <= 0xB3 || // sound and music
		key == 0xE7 || key >= 0xFF // text, and no key at all
}
