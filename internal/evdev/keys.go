package evdev

import "tivilauncher/internal/remote"

// keyCodes gives the key of Linux for each one that the bridge can send. X11 adds 8
// to them, and only knows codes up to 255.
var keyCodes = map[remote.Key]uint16{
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
	remote.KeyApps:           127, // KEY_COMPOSE, the key called Menu
	remote.KeyBrowserBack:    158, // KEY_BACK
	remote.KeyMediaPlayPause: 164,
	remote.KeyF20:            190,
	remote.KeyF21:            191,
	remote.KeyF22:            192,
	remote.KeyF23:            193,
	remote.KeyF24:            194,
}

// KeyCode returns the key of Linux for one of the bridge.
func KeyCode(key remote.Key) (uint16, bool) {
	code, ok := keyCodes[key]
	return code, ok
}
