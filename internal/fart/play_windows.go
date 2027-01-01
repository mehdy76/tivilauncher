package fart

import (
	"math/rand/v2"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procPlaySound = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

const (
	sndAsync     = 0x0001
	sndNoDefault = 0x0002 // silence rather than the "ding" of Windows
	sndMemory    = 0x0004
)

var (
	start sync.Once
	asked = make(chan struct{}, 1)
	// sounds stay here for good: Windows reads them after PlaySound has returned.
	sounds [][]byte
)

// Play starts one of the sounds, in place of the one that plays. It never waits: Windows
// can take long to open the output, and keys must not.
func Play() {
	start.Do(func() { go serve() })
	select {
	case asked <- struct{}{}:
	default: // one is about to start
	}
}

func serve() {
	for i, s := range shapes {
		sounds = append(sounds, wav(s.samples(uint64(i))))
	}
	for range asked {
		_ = play(sounds[rand.IntN(len(sounds))]) //nolint:gosec // nothing secret in there
	}
}

// play reports whether Windows took the sound. Without any output, it does not.
func play(sound []byte) bool {
	ok, _, _ := procPlaySound.Call(uintptr(unsafe.Pointer(&sound[0])), 0, sndAsync|sndNoDefault|sndMemory)
	return ok != 0
}
