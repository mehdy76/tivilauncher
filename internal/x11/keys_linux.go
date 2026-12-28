package x11

import (
	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/remote"
)

// evdevOffset is between the codes of the keys in the kernel and in X.
const evdevOffset = 8

// codes are those of the kernel (linux/input-event-codes.h). By code rather than by
// name: the usual keymap calls F20 to F23 otherwise.
var codes = map[remote.Key]xproto.Keycode{
	remote.KeyEscape:         1,
	remote.KeyBackspace:      14,
	remote.KeyEnter:          28,
	remote.KeySpace:          57,
	remote.KeyUp:             103,
	remote.KeyLeft:           105,
	remote.KeyRight:          106,
	remote.KeyDown:           108,
	remote.KeyVolumeDown:     114,
	remote.KeyVolumeUp:       115,
	remote.KeyApps:           127,
	remote.KeyBrowserBack:    158,
	remote.KeyMediaPlayPause: 164,
	remote.KeyF20:            190,
	remote.KeyF21:            191,
	remote.KeyF22:            192,
	remote.KeyF23:            193,
	remote.KeyF24:            194,
}

// KeyCode returns the code that X gives to a key.
func KeyCode(key remote.Key) (code xproto.Keycode, known bool) {
	code, known = codes[key]
	return code + evdevOffset, known
}

// NumLock returns the modifier that this key sets, 0 when there is none.
func (c *Conn) NumLock() uint16 {
	const numLock = 0xFF7F // XK_Num_Lock
	setup := xproto.Setup(c.Conn)
	keys, err := xproto.GetKeyboardMapping(c.Conn, setup.MinKeycode, byte(setup.MaxKeycode-setup.MinKeycode+1)).Reply()
	if err != nil {
		return 0
	}
	modifiers, err := xproto.GetModifierMapping(c.Conn).Reply()
	if err != nil {
		return 0
	}
	per, width := int(modifiers.KeycodesPerModifier), int(keys.KeysymsPerKeycode)
	for i, code := range modifiers.Keycodes {
		if code < setup.MinKeycode {
			continue // an empty place
		}
		first := int(code-setup.MinKeycode) * width
		for _, sym := range keys.Keysyms[first : first+width] {
			if sym == numLock {
				return 1 << (i / per)
			}
		}
	}
	return 0
}
