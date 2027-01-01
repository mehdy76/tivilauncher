package scream

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
)

const (
	rate   = 24000
	header = 44
	// peak is the most that it reaches, whatever it is made of.
	peak = 0.85
)

// Shriek returns a new one, as a WAV file in mono and 16 bits.
func Shriek() []byte {
	samples := shriek(rand.Float64)
	top := 0.0
	for _, s := range samples {
		top = max(top, math.Abs(s))
	}
	size := 2 * len(samples)
	out := make([]byte, header, header+size)
	copy(out, "RIFF")
	binary.LittleEndian.PutUint32(out[4:], uint32(header-8+size))
	copy(out[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(out[16:], 16)
	binary.LittleEndian.PutUint16(out[20:], 1) // plain samples
	binary.LittleEndian.PutUint16(out[22:], 1) // mono
	binary.LittleEndian.PutUint32(out[24:], rate)
	binary.LittleEndian.PutUint32(out[28:], 2*rate)
	binary.LittleEndian.PutUint16(out[32:], 2)
	binary.LittleEndian.PutUint16(out[34:], 16)
	copy(out[36:], "data")
	binary.LittleEndian.PutUint32(out[40:], uint32(size))
	for _, s := range samples {
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(s/top*peak*math.MaxInt16)))
	}
	return out
}

// resonance is one of the hollows of a throat: it rings at a pitch, in Hz.
type resonance struct{ a, b, gain, one, two float64 }

func hollow(pitch, width, gain float64) *resonance {
	r := math.Exp(-math.Pi * width / rate)
	return &resonance{a: 2 * r * math.Cos(2*math.Pi*pitch/rate), b: -r * r, gain: gain * (1 - r)}
}

func (r *resonance) ring(in float64) float64 {
	out := r.gain*in + r.a*r.one + r.b*r.two
	r.one, r.two = out, r.one
	return out
}

func ring(throat []*resonance, in float64) (sum float64) {
	for _, r := range throat {
		sum += r.ring(in)
	}
	return sum
}

// shriek is a blow, then a throat that tears, and a beast under it. What frightens in a
// scream is how rough it is: it beats 30 to 150 times a second, and the voice breaks.
// random is between 0 and 1.
func shriek(random func() float64) []float64 {
	between := func(low, high float64) float64 { return low + random()*(high-low) }
	pitch := between(880, 1150)
	rivals := [3]float64{1, between(1.055, 1.075), between(1.40, 1.43)} // as false as can be
	rough, deep := between(62, 82), between(52, 66)
	breaks := [2]float64{between(0.4, 0.65), between(0.85, 1.1)} // when the voice cracks
	wide := between(0.95, 1.1)
	throat := []*resonance{hollow(1050*wide, 160, 3), hollow(1750*wide, 200, 3), hollow(2900*wide, 260, 4), hollow(3900*wide, 350, 3)}
	chest := []*resonance{hollow(320*wide, 90, 5), hollow(760*wide, 140, 4), hollow(1500*wide, 220, 2)}
	air := []*resonance{hollow(3400, 1400, 1), hollow(6200, 2600, 1)}

	var phases [3]float64
	growl, blow, drift := 0.0, 0.0, 0.0
	length := lasts.Seconds()
	count := int(length * rate)
	cries, beasts, airs, out := make([]float64, count), make([]float64, count), make([]float64, count), make([]float64, count)
	for i := range out {
		t := float64(i) / rate
		noise := 2*random() - 1
		drift += (noise*3 - drift) * 0.012 // no throat holds such a note

		// It leaps an octave at once, climbs, and falls apart at the end.
		bend := 0.5 + 0.5*smooth(0, 0.07, t) + 0.22*smooth(0.1, length*0.6, t) - 0.5*smooth(length*0.72, length, t)
		bend *= 1 + 0.25*drift + 0.025*math.Sin(2*math.Pi*9*t)
		torn := 0.25
		for _, at := range breaks {
			if t > at && t < at+0.16 {
				bend *= 0.74
				torn = 0.9
			}
		}
		cry := 0.0
		for j, rival := range rivals {
			phases[j] += pitch * rival * bend / rate
			phases[j] = math.Mod(phases[j], 2)
			part := phases[j] - math.Floor(phases[j])
			wave := math.Exp(-9*part) - 0.11 // a throat claps, it does not hum
			if phases[j] >= 1 {
				wave *= 1 - torn // every other clap is weaker: an octave below appears
			}
			cry += wave
		}
		cries[i] = ring(throat, cry)

		growl += deep * (1 + 0.5*drift) * (1 + 0.5*bend) / rate
		growl -= math.Floor(growl)
		beasts[i] = ring(chest, math.Exp(-5*growl)-0.2+0.12*noise)
		airs[i] = ring(air, noise)
	}
	level(cries)
	level(beasts)
	level(airs)
	for i := range out {
		t := float64(i) / rate

		// The blow: a drum that drops from 190 to 45 Hz, and a crack.
		blow += (45 + 145*math.Exp(-t/0.05)) / rate
		hit := 1.3*math.Sin(2*math.Pi*blow)*math.Exp(-t/0.14) + 2*(2*random()-1)*math.Exp(-t/0.025)

		// The cry falls apart while the beast comes closer.
		near := smooth(length*0.6, length, t)
		sum := (1-0.4*near)*cries[i] + (0.35+0.35*near)*beasts[i] + 0.2*airs[i]
		sum = sum*(0.55+0.45*math.Sin(2*math.Pi*rough*t+math.Sin(2*math.Pi*3.1*t))) + hit
		slope := min(1, t/0.002, (length-t)/0.18)
		out[i] = math.Tanh(1.2*sum) * slope
	}
	return out
}

// level makes a layer as strong as the others.
func level(layer []float64) {
	sum := 0.0
	for _, s := range layer {
		sum += s * s
	}
	strength := math.Sqrt(sum / float64(len(layer)))
	for i := range layer {
		layer[i] /= strength
	}
}
