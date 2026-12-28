package speech

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAvailable(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "voices"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range append(slices.Clone(files[1:]), recording(Voices[1]), recording("unknown")) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if Installed(dir) {
		t.Error("installed without its library")
	}
	if err := os.WriteFile(filepath.Join(dir, files[0]), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Available(dir); !slices.Equal(got, Voices[1:2]) {
		t.Errorf("got %q", got)
	}
}

func TestChoose(t *testing.T) {
	all := []string{"a", "b"}
	for _, c := range []struct {
		available     []string
		setting, want string
	}{{all, "", "a"}, {all, "b", "b"}, {all, "gone", "a"}, {all, Off, Off}, {nil, "a", Off}} {
		if got := Choose(c.available, c.setting); got != c.want {
			t.Errorf("%v: %q", c, got)
		}
	}
}

func TestReadWAV(t *testing.T) {
	s := sound{samples: []float32{0, 0.5, -1}, rate: sampleRate}
	got, err := readWAV(wavFile(s))
	if err != nil || got.rate != s.rate || len(got.samples) != 3 || got.samples[1] < 0.49 || got.samples[2] > -0.99 {
		t.Errorf("%+v, %v", got, err)
	}
	for _, bad := range [][]byte{nil, []byte("RIFF1234WAVE"), wavFile(s)[:40], wavFile(sound{rate: sampleRate})} {
		if _, err := readWAV(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func wavFile(s sound) []byte {
	pcm, le := s.pcm(), binary.LittleEndian
	out := le.AppendUint32([]byte("RIFF"), uint32(36+len(pcm)))
	out = le.AppendUint32(append(out, "WAVEfmt "...), 16)
	out = le.AppendUint32(append(out, 1, 0, 1, 0), uint32(s.rate))
	out = le.AppendUint32(out, uint32(2*s.rate))
	out = le.AppendUint32(append(append(out, 2, 0, 16, 0), "data"...), uint32(len(pcm)))
	return append(out, pcm...)
}
