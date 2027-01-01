// Package fart makes the noise of the buttons of the remote.
package fart

import (
	"embed"
	"encoding/binary"
	"math/rand/v2"
)

// How loud the noise is.
const (
	Off    = "off"
	Quiet  = "quiet"
	Normal = "normal"
	Loud   = "loud"
)

// gains leave the film louder than the buttons, but for Loud.
var gains = map[string]float64{Quiet: 0.2, Normal: 0.5, Loud: 1}

// Valid reports whether it is one of the above.
func Valid(volume string) bool { return volume == Off || gains[volume] != 0 }

// See sounds/README.md. All of them are as loud, in 16 bits after a header of 44 bytes.
//
//go:embed sounds/*.wav
var files embed.FS

const header = 44

func load() (sounds [][]byte) {
	list, _ := files.ReadDir("sounds") // embedded: it cannot fail
	for _, f := range list {
		sound, _ := files.ReadFile("sounds/" + f.Name())
		sounds = append(sounds, sound)
	}
	return sounds
}

// another picks a sound at random, but never the last one again.
func another(last, count int) int {
	next := rand.IntN(count - 1) //nolint:gosec // nothing secret in there
	if next >= last {
		next++
	}
	return next
}

// scaled returns a copy of the sound, louder or not.
func scaled(sound []byte, gain float64) []byte {
	out := append([]byte(nil), sound...)
	for i := header; i+1 < len(out); i += 2 {
		sample := int16(binary.LittleEndian.Uint16(out[i:]))
		binary.LittleEndian.PutUint16(out[i:], uint16(int16(float64(sample)*gain)))
	}
	return out
}
