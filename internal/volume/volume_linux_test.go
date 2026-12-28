package volume

import (
	"slices"
	"testing"

	"tivilauncher/internal/pulse"
	"tivilauncher/internal/pulse/pulsetest"
)

func TestVolume(t *testing.T) {
	// Two channels, the right one at half of the left one.
	s := &pulsetest.Server{Sinks: []pulsetest.Sink{{Index: 5, Name: "tv", Volumes: []uint32{pulse.Norm / 2, pulse.Norm / 4}, Muted: true}}}
	pulsetest.Start(t, s)
	check := func(what string, err error, muted bool, volumes ...uint32) {
		t.Helper()
		s.Lock()
		defer s.Unlock()
		if err != nil || s.Sinks[0].Muted != muted || !slices.EqualFunc(s.Sinks[0].Volumes, volumes, near) {
			t.Errorf("%s: %v, muted %v, %v; want %v, %v", what, err, s.Sinks[0].Muted, s.Sinks[0].Volumes, muted, volumes)
		}
	}
	check("down", Step(false), true, 31457, 15729)
	check("up", Step(true), false, 32768, 16384)
	check("toggle", ToggleMute(), true, 32768, 16384)
	check("level", SetLevel(1), true, 65536, 32768)
	check("up at the top", Step(true), false, 65536, 32768)
	check("toggle", ToggleMute(), true, 65536, 32768)
	check("silence", Set(0), true, 0, 0)
	check("from silence", Set(30), false, 19661, 19661)
	if level, err := Level(); err != nil || level < 0.299 || level > 0.301 {
		t.Errorf("level: %v, %v", level, err)
	}
	if Set(101) == nil || Set(-1) == nil || SetLevel(2) == nil {
		t.Error("a level out of range was accepted")
	}
}

// near allows the rounding of a balance kept from one level to the next.
func near(a, b uint32) bool { return max(a, b)-min(a, b) <= 2 }

func TestNoOutput(t *testing.T) {
	pulsetest.Start(t, &pulsetest.Server{})
	if _, err := Level(); err == nil || Step(true) == nil {
		t.Error("no output, no error")
	}
}
