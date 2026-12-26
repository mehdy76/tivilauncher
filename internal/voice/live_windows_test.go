package voice

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLive is a check by hand: it passes the WAV files of a folder, 16 kHz mono
// without extra headers, through the detector and whisper as a microphone would.
//
//	$env:VOICE_DIR = "…\whisper"; $env:VOICE_WAVS = "…"; go test -v -run 'Live$' ./internal/voice
func TestLive(t *testing.T) {
	dir, wavs := os.Getenv("VOICE_DIR"), os.Getenv("VOICE_WAVS")
	if dir == "" || wavs == "" {
		t.Skip("set VOICE_DIR and VOICE_WAVS to run it")
	}
	files, _ := filepath.Glob(filepath.Join(wavs, "*.wav"))
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		sound := make([]int16, (len(data)-46)/2)
		for i := range sound {
			sound[i] = int16(binary.LittleEndian.Uint16(data[46+2*i:]))
		}
		s := New(Options{Dir: dir})
		s.sources = []Source{fake{name: "pc", opens: true, hold: true,
			sound: join16(noise(500*time.Millisecond, 0.002), sound, noise(1500*time.Millisecond, 0.002))}}
		began := time.Now()
		text, err := s.Listen(t.Context(), "fr")
		t.Logf("%s %.1fs: %q in %v %v -> %+v", filepath.Base(file), float64(len(sound))/Rate, text,
			time.Since(began).Round(time.Millisecond), err, Parse(text, testApps))
	}
}

// TestLiveMicrophone opens the microphone of this PC for one second. The sound
// is only counted.
func TestLiveMicrophone(t *testing.T) {
	if os.Getenv("VOICE_MICROPHONE") == "" {
		t.Skip("set VOICE_MICROPHONE to run it")
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	count := 0
	err := pcMicrophone{}.Record(ctx, func(samples []int16) { count += len(samples) })
	t.Logf("%v of sound, %v", duration(count), err)
}
