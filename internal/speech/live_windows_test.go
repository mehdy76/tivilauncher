package speech

import (
	"encoding/binary"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	liveDir    = flag.String("live", "", "folder of the installed voices")
	liveVoices = flag.String("voices", "", "recordings to imitate, instead of those installed")
	liveOut    = flag.String("out", "", "where to write what was said")
	liveText   = flag.String("text", "Bonjour ! Je suis l’assistant de votre télévision. Demain, il fera beau, avec douze degrés dans l’après-midi.", "")
)

func wavFile(s sound) []byte {
	pcm, le := s.pcm(), binary.LittleEndian
	out := le.AppendUint32([]byte("RIFF"), uint32(36+len(pcm)))
	out = le.AppendUint32(append(out, "WAVEfmt "...), 16)
	out = le.AppendUint32(append(out, 1, 0, 1, 0), uint32(s.rate))
	out = le.AppendUint32(out, uint32(2*s.rate))
	out = le.AppendUint32(append(append(out, 2, 0, 16, 0), "data"...), uint32(len(pcm)))
	return append(out, pcm...)
}

// TestLive needs the installed voices; see docs/speech.md.
func TestLive(t *testing.T) {
	if *liveDir == "" {
		t.Skip("no -live")
	}
	from, out := *liveVoices, *liveOut
	if from == "" {
		from = filepath.Join(*liveDir, "voices")
	}
	t.Chdir(*liveDir)
	begun := time.Now()
	e, err := load()
	if err != nil {
		t.Fatal(err)
	}
	defer e.close()
	t.Logf("loaded in %v", time.Since(begun).Round(time.Millisecond))
	files, _ := filepath.Glob(filepath.Join(from, "*.wav"))
	if len(files) == 0 {
		t.Fatal("no voice")
	}
	for _, file := range files {
		voice, err := readVoice(file)
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		said := sound{rate: sampleRate}
		begun, first := time.Now(), time.Duration(0)
		for _, sentence := range split(*liveText, true) {
			if err := e.say(spoken(sentence), voice, func(samples []float32) {
				if first == 0 {
					first = time.Since(begun)
				}
				said.samples = append(said.samples, samples...)
			}); err != nil {
				t.Errorf("%s: %v", file, err)
			}
		}
		t.Logf("%-14s %.1f s of sound in %.1f s, the first after %.1f s", strings.TrimSuffix(filepath.Base(file), ".wav"),
			float64(len(said.samples))/sampleRate, time.Since(begun).Seconds(), first.Seconds())
		if out != "" {
			if err := os.WriteFile(filepath.Join(out, filepath.Base(file)), wavFile(said), 0o600); err != nil {
				t.Error(err)
			}
		}
	}
}
