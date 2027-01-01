// Package gibbon sings like a gibbon, now and then. Their song is almost a pure tone that
// glides: it is computed, and no two are the same.
package gibbon

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
	"time"
)

// How often it sings.
const (
	Off       = "off"
	Rare      = "rare"
	Sometimes = "sometimes"
	Often     = "often"
)

// waits are the shortest and the longest silence between two songs.
var waits = map[string][2]time.Duration{
	Rare:      {30 * time.Minute, 90 * time.Minute},
	Sometimes: {8 * time.Minute, 25 * time.Minute},
	Often:     {time.Minute, 5 * time.Minute},
}

// Valid reports whether it is one of the above.
func Valid(often string) bool { return often == Off || waits[often][1] != 0 }

// Wait picks the silence before the next song. It is zero for Off.
func Wait(often string) time.Duration {
	w := waits[often]
	return w[0] + time.Duration(rand.Float64()*float64(w[1]-w[0])) //nolint:gosec // nothing secret in there
}

const (
	rate   = 24000
	header = 44
	peak   = 0.7
)

// note glides from one pitch to the next, in Hz, all along its length in seconds.
type note struct {
	pitches       []float64
	length, pause float64
	loud          float64
}

// Song returns a new one, as a WAV file in mono and 16 bits.
func Song() []byte { return wav(echo(sing(compose(rand.Float64)))) }

// compose picks one of three songs. random is between 0 and 1.
func compose(random func() float64) []note {
	between := func(low, high float64) float64 { return low + random()*(high-low) }
	voice := between(0.85, 1.2) // each gibbon has its own
	var notes []note
	add := func(length, pause, loud float64, pitches ...float64) {
		for i := range pitches {
			pitches[i] *= voice * between(0.97, 1.03)
		}
		notes = append(notes, note{pitches, length, pause, loud})
	}
	switch int(random() * 3) {
	case 0: // the great call of the females: it climbs, hurries, and comes down
		count := 5 + int(random()*4)
		for i := range count {
			up := float64(i) / float64(count-1)
			add(0.75-0.45*up, 0.22-0.16*up, 0.5+0.5*up, 480+220*up, 620+480*up, 800+600*up)
		}
		add(between(0.9, 1.3), 0.1, 1, 1050, 1450, 1300, 700)
		add(0.5, 0, 0.5, 800, 560)
	case 1: // hoots, then a cry
		for range 1 + int(random()*3) {
			for range 2 + int(random()*3) {
				add(between(0.13, 0.2), between(0.08, 0.14), 0.55, 480, 620, 560)
			}
			add(between(0.45, 0.7), between(0.25, 0.5), 1, 560, 1250, 1150, 720)
		}
	default: // long wails
		for range 2 + int(random()*2) {
			add(between(0.8, 1.3), between(0.2, 0.45), 1, 520, between(950, 1300), between(900, 1200), 600)
			add(between(0.15, 0.25), between(0.15, 0.3), 0.6, 600, 900)
		}
	}
	return notes
}

func sing(notes []note) (samples []float64) {
	phase := 0.0
	for _, n := range notes {
		count := int(n.length * rate)
		for i := range count {
			at := float64(i) / float64(count)
			seconds := float64(i) / rate
			pitch := glide(n.pitches, at) * (1 + 0.006*math.Sin(2*math.Pi*6*seconds))
			phase += 2 * math.Pi * pitch / rate
			tone := math.Sin(phase) + 0.18*math.Sin(2*phase) + 0.06*math.Sin(3*phase)
			// Without a slope at both ends, it clicks.
			slope := min(1, seconds/0.03, (n.length-seconds)/0.06)
			samples = append(samples, tone*n.loud*slope*(0.6+0.4*math.Sin(math.Pi*at)))
		}
		samples = append(samples, make([]float64, int(n.pause*rate))...)
	}
	return samples
}

// glide is the pitch at a moment between 0 and 1, without corners.
func glide(pitches []float64, at float64) float64 {
	place := at * float64(len(pitches)-1)
	i := min(int(place), len(pitches)-2)
	part := place - float64(i)
	part = part * part * (3 - 2*part)
	return pitches[i] * math.Pow(pitches[i+1]/pitches[i], part)
}

// echo puts it in a forest.
func echo(dry []float64) []float64 {
	out := make([]float64, len(dry)+rate*8/10)
	copy(out, dry)
	for _, tree := range []struct{ late, loud float64 }{{0.09, 0.22}, {0.17, 0.16}, {0.29, 0.12}, {0.43, 0.08}, {0.71, 0.04}} {
		late := int(tree.late * rate)
		for i, s := range dry {
			out[i+late] += s * tree.loud
		}
	}
	return out
}

func wav(samples []float64) []byte {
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
