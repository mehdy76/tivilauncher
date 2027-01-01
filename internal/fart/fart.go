// Package fart makes the noise of the buttons of the remote. The sounds are computed: there
// is no recording to ship, nor to credit.
package fart

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"time"
)

const sampleRate = 44100

// shape is one of the sounds.
type shape struct {
	length   time.Duration
	from, to float64 // flaps per second, at the start and at the end
	loose    float64 // how uneven the flaps are, from 0 to 1
}

// Short: arrows are pressed quickly, and each press cuts the previous sound.
var shapes = []shape{
	{length: 320 * time.Millisecond, from: 105, to: 62, loose: 0.25},
	{length: 240 * time.Millisecond, from: 88, to: 130, loose: 0.20},
	{length: 450 * time.Millisecond, from: 78, to: 48, loose: 0.40},
	{length: 380 * time.Millisecond, from: 140, to: 85, loose: 0.30},
}

// resonances give the flaps their body, including on the small speakers of a TV, which
// play nothing as low as the flaps themselves.
var resonances = []struct{ hertz, decay, gain float64 }{
	{190, 60, 1}, {430, 95, 0.8}, {950, 180, 0.35},
}

// samples are between -1 and 1. The same seed gives the same sound.
func (s shape) samples(seed uint64) []float64 {
	random := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // nothing secret in there
	uneven := func() float64 { return 1 + s.loose*(2*random.Float64()-1) }
	out := make([]float64, int(s.length.Seconds()*sampleRate))
	phase, pace, force, since := 1.0, 1.0, 1.0, 0.0
	peak := 0.0
	for i := range out {
		done := float64(i) / float64(len(out))
		if phase >= 1 { // the next flap
			phase--
			pace, force, since = uneven(), uneven(), 0
		}
		phase += pace * (s.from + (s.to-s.from)*done) / sampleRate
		value := 0.25 * (2*random.Float64() - 1) * math.Exp(-250*since) // air
		for _, r := range resonances {
			value += r.gain * math.Exp(-r.decay*since) * math.Sin(2*math.Pi*r.hertz*since)
		}
		since += 1.0 / sampleRate
		// Without these slopes, the sound starts and ends with a click.
		out[i] = math.Tanh(1.5*force*value) * min(1, done*25, (1-done)*5)
		peak = max(peak, math.Abs(out[i]))
	}
	for i := range out {
		out[i] *= loudness / peak
	}
	return out
}

// loudness leaves the film louder than the buttons.
const loudness = 0.6

// wav is a whole file, which is what Windows plays from memory.
func wav(samples []float64) []byte {
	var b bytes.Buffer
	size := uint32(2 * len(samples))
	put := func(values ...any) {
		for _, v := range values {
			_ = binary.Write(&b, binary.LittleEndian, v) // a Buffer takes everything
		}
	}
	put([]byte("RIFF"), 36+size, []byte("WAVEfmt "), uint32(16), uint16(1), uint16(1),
		uint32(sampleRate), uint32(2*sampleRate), uint16(2), uint16(16), []byte("data"), size)
	for _, v := range samples {
		put(int16(v * math.MaxInt16))
	}
	return b.Bytes()
}
