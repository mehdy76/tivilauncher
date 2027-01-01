package fart

import (
	"context"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/signal"
)

// pressedEvent says that a button of the remote went down.
const pressedEvent = `Local\TiviLauncherRemotePressed`

// TellPressed is for the bridge: the launcher knows the setting. It fails when no launcher
// listens.
func TellPressed() error { return signal.Send(pressedEvent) }

// OnPressed is for the launcher.
func OnPressed(ctx context.Context, pressed func()) error {
	return signal.Listen(ctx, pressedEvent, pressed)
}

var procPlaySound = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")

const (
	sndAsync     = 0x0001
	sndNoDefault = 0x0002 // silence rather than the "ding" of Windows
	sndMemory    = 0x0004
)

// request is a sound to play, or nil for one of ours. Without a volume, it is silence.
type request struct {
	volume string
	sound  []byte
}

var (
	start sync.Once
	asked = make(chan request, 1)
)

// Play starts one of the sounds, in place of the one that plays. It never waits: Windows
// can take long to open the output, and keys must not.
func Play(volume string) { PlayThis(volume, nil) }

// PlayThis does the same with a sound in 16 bits, after a header of 44 bytes.
func PlayThis(volume string, sound []byte) {
	if gains[volume] == 0 {
		return
	}
	start.Do(func() { go serve() })
	select {
	case asked <- request{volume, sound}:
	default: // one is about to start
	}
}

// Stop cuts the sound that plays.
func Stop() {
	start.Do(func() { go serve() })
	asked <- request{}
}

func serve() {
	sounds := load()
	last := 0
	var playing []byte // Windows reads it after PlaySound has returned, until the next one
	for r := range asked {
		if r.volume == "" {
			_, _, _ = procPlaySound.Call(0, 0, 0)
			continue
		}
		if r.sound == nil {
			last = another(last, len(sounds))
			r.sound = sounds[last]
		}
		sound := scaled(r.sound, gains[r.volume])
		// Without any output, Windows refuses: there is nobody to hear it anyway.
		_, _, _ = procPlaySound.Call(uintptr(unsafe.Pointer(&sound[0])), 0, sndAsync|sndNoDefault|sndMemory)
		runtime.KeepAlive(playing)
		playing = sound
	}
}
