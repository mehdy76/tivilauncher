package fart

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestSounds(t *testing.T) {
	for i, s := range shapes {
		samples := s.samples(uint64(i))
		peak := 0.0
		for _, v := range samples {
			peak = max(peak, math.Abs(v)) // NaN stays
		}
		if math.Abs(peak-loudness) > 1e-9 {
			t.Errorf("sound %d: peak %v, want %v", i, peak, loudness)
		}
		if first, last := samples[0], samples[len(samples)-1]; math.Abs(first) > 0.01 || math.Abs(last) > 0.01 {
			t.Errorf("sound %d clicks: starts at %v, ends at %v", i, first, last)
		}
		file := wav(samples)
		if got, want := len(file), 44+2*len(samples); got != want {
			t.Errorf("sound %d: %d bytes, want %d", i, got, want)
		}
		if got := binary.LittleEndian.Uint32(file[4:]); int(got) != len(file)-8 {
			t.Errorf("sound %d: the header says %d bytes", i, got)
		}
	}
}
