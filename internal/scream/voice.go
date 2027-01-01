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

// shriek is three throats that do not agree, breath, and a growl under them. random is
// between 0 and 1.
func shriek(random func() float64) []float64 {
	between := func(low, high float64) float64 { return low + random()*(high-low) }
	pitch := between(620, 900)
	throats := [3]float64{1, between(1.05, 1.1), between(1.4, 1.52)}
	shake := between(24, 36)
	var phases [3]float64
	growl, breath := 0.0, 0.0
	length := lasts.Seconds()
	out := make([]float64, int(length*rate))
	for i := range out {
		t := float64(i) / rate
		// It leaps up, holds, then falls.
		bend := 0.55 + 0.45*min(1, t/0.12) + 0.12*math.Sin(2*math.Pi*2.3*t) - 0.4*max(0, t-length*0.65)
		sum := 0.0
		for j, ratio := range throats {
			phases[j] += pitch * ratio * bend * (1 + 0.03*math.Sin(2*math.Pi*shake*t+float64(j))) / rate
			phases[j] -= math.Floor(phases[j])
			sum += math.Sin(2*math.Pi*phases[j]) + 0.6*math.Sin(4*math.Pi*phases[j]) + 0.4*math.Sin(6*math.Pi*phases[j])
		}
		growl += 75 * bend / rate
		growl -= math.Floor(growl)
		breath = 0.6*breath + 0.4*(2*random()-1)
		sum = sum*(0.75+0.25*math.Sin(2*math.Pi*shake*t)) + 1.2*(2*growl-1) + 1.6*breath
		slope := min(1, t/0.008, (length-t)/0.3)
		out[i] = math.Tanh(1.1*sum) * slope
	}
	return out
}
