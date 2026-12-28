package speech

import (
	"bytes"
	"slices"
	"testing"

	"github.com/ebitengine/purego"

	"tivilauncher/internal/pulse/pulsetest"
)

func TestPlayer(t *testing.T) {
	s := &pulsetest.Server{}
	pulsetest.Start(t, s)
	p, err := openPlayer()
	if err != nil {
		t.Fatal(err)
	}
	first, second := []float32{0, 0.5, -1}, []float32{0.25, 0.25}
	for _, samples := range [][]float32{first, nil, second} {
		if err := p.add(samples); err != nil {
			t.Fatal(err)
		}
		p.start()
	}
	p.finish()
	s.Lock()
	defer s.Unlock()
	want := append(sound{samples: first}.pcm(), sound{samples: second}.pcm()...)
	if !bytes.Equal(s.Played, want) || !s.Triggered || !s.Drained {
		t.Errorf("played % x, triggered %v, drained %v", s.Played, s.Triggered, s.Drained)
	}
}

// A voice that is not installed, or a library that is not there, is an error.
func TestLoadWithoutLibrary(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := load(); err == nil {
		t.Error("loaded nothing")
	}
}

// The library calls hear as a function of C, with a number with a point among
// the arguments.
func TestCallback(t *testing.T) {
	var got []float32
	e := &engine{heard: func(samples []float32) { got = samples }}
	var call func(samples *float32, n int32, progress float32, arg uintptr) int32
	purego.RegisterFunc(&call, purego.NewCallback(e.hear))
	samples := []float32{0.5, -0.5, 1}
	if more := call(&samples[0], 2, 0.5, 0); more != 1 || !slices.Equal(got, samples[:2]) {
		t.Errorf("%d, %v", more, got)
	}
}
