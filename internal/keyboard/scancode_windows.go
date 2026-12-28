// Package keyboard injects keystrokes and intercepts the wrong ones Windows
// derives from the remote.
package keyboard

import "tivilauncher/internal/remote"

// physicalKey is what a key looks like to the driver. The extended flag tells
// the arrows from the numeric keypad, which shares their scan codes.
type physicalKey struct {
	scan     uint16
	extended bool
}

// MapVirtualKey is not used: it resolves arrows to their keypad twins.
var physicalKeys = map[remote.Key]physicalKey{
	remote.KeyEnter:          {0x1C, false},
	remote.KeyEscape:         {0x01, false},
	remote.KeyLeft:           {0x4B, true},
	remote.KeyUp:             {0x48, true},
	remote.KeyRight:          {0x4D, true},
	remote.KeyDown:           {0x50, true},
	remote.KeyApps:           {0x5D, true},
	remote.KeyF20:            {0x6B, false},
	remote.KeyF21:            {0x6C, false},
	remote.KeyF22:            {0x6D, false},
	remote.KeyF23:            {0x6E, false},
	remote.KeyF24:            {0x76, false},
	remote.KeyVolumeDown:     {0x2E, true},
	remote.KeyVolumeUp:       {0x30, true},
	remote.KeyBackspace:      {0x0E, false},
	remote.KeySpace:          {0x39, false},
	remote.KeyBrowserBack:    {0x6A, true},
	remote.KeyMediaPlayPause: {0x22, true},
}

// ghostKeys are the wrong keys, as measured in reference/remote-probe.log.
var ghostKeys = []remote.Key{remote.KeyRight, remote.KeyF22, remote.KeyApps}

const (
	flagExtended = 0x01 // LLKHF_EXTENDED
	flagInjected = 0x10 // LLKHF_INJECTED
	flagUp       = 0x80 // LLKHF_UP
)

// passThrough spares shortcuts such as Ctrl+Right: held back, they would be
// replayed after the modifier's release. The remote never sends modifiers.
// Key-ups still go to the engine, which may be holding back their key-down.
func passThrough(down, modifierHeld bool) bool { return down && modifierHeld }

// ghostCandidate tells whether a hooked keystroke could come from the remote.
func ghostCandidate(vk, scan, flags uint32) (remote.GhostKey, bool) {
	if flags&flagInjected != 0 {
		return remote.GhostKey{}, false
	}
	for _, key := range ghostKeys {
		physical := physicalKeys[key]
		if vk == uint32(key) && scan == uint32(physical.scan) && (flags&flagExtended != 0) == physical.extended {
			return remote.GhostKey{Key: key, Down: flags&flagUp == 0}, true
		}
	}
	return remote.GhostKey{}, false
}
