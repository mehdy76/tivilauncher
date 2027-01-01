package noise

import (
	"encoding/binary"
	"math"
	"math/rand/v2"
)

const (
	rate   = 32000
	header = 44
	peak   = 0.8
	most   = 0.2 // on average where it sounds: a plain wave would be much louder than a voice
	// Steps is how many levels there are for a second of sound.
	Steps = 20
)

// Sound is a noise ready to play.
type Sound struct {
	WAV     []byte    // in mono and 16 bits
	Levels  []float64 // how loud it is along the way, from 0 to 1, for a picture to follow
	Seconds float64
}

// Play makes the sound of a recipe that Read gave.
func (r Recipe) Play() Sound {
	end := 0.0
	for _, l := range r.Layers {
		end = max(end, l.Start+l.Length+float64(l.Times-1)*l.Every)
	}
	samples := make([]float64, int(min(end, maxSeconds)*rate))
	for _, l := range r.Layers {
		for i := range l.Times {
			l.add(samples, l.Start+float64(i)*l.Every)
		}
	}
	samples = echo(samples, r.Echo)
	// What was cut at the longest length, and the end of the echo, would click.
	fade := min(len(samples), rate/50)
	for i := range fade {
		samples[len(samples)-1-i] *= float64(i) / float64(fade)
	}
	return finish(samples)
}

// add plays the layer once, from a moment in seconds.
func (l Layer) add(out []float64, from float64) {
	first, count := int(from*rate), int(l.Length*rate)
	if first >= len(out) {
		return
	}
	slope := min(0.004, l.Length/4) // without it, both ends click
	var phase, brown, crackle, target float64
	var throat [3]resonator
	low, high := [2]onePole{}, [2]onePole{}
	lowBy, highBy := poleFor(l.Low), poleFor(l.High)
	for i := range min(count, len(out)-first) {
		at, seconds := float64(i)/float64(count), float64(i)/rate
		swing := math.Sin(2 * math.Pi * l.Speed * seconds)
		pitch := glide(l.Pitch, at, true) * math.Pow(2, l.Wobble*swing/12)
		if i%(rate/200) == 0 {
			target = rand.Float64() //nolint:gosec // nothing secret in there
		}
		crackle += (target - crackle) * 0.05
		pitch *= 1 + 0.12*l.Rough*(crackle-0.5)
		step := min(pitch/rate, 0.45)
		phase += step
		phase -= math.Floor(phase)
		s := l.wave(phase, step, &brown)
		if len(l.Vowels) > 0 {
			s = l.speak(s, at, i, &throat)
		}
		for k := range high {
			s = high[k].below(s, highBy)
		}
		if l.Low > 20 {
			for k := range low {
				s -= low[k].below(s, lowBy)
			}
		}
		loud := glide(l.Loud, at, false) * (1 - l.Tremble*(0.5-0.5*swing)) * (1 - 0.85*l.Rough*crackle)
		loud *= min(1, seconds/slope, (l.Length-seconds)/slope)
		out[first+i] += s * loud
	}
}

func (l Layer) wave(phase, step float64, brown *float64) float64 {
	white := 2*rand.Float64() - 1 //nolint:gosec // nothing secret in there
	switch l.Wave {
	case "noise":
		return 0.7 * white
	case "rumble":
		*brown = 0.985*(*brown) + 0.12*white
		return 1.6 * *brown
	case "triangle":
		return 4*math.Abs(phase-0.5) - 1
	case "square":
		half := phase + 0.5
		return 0.6 * (sign(phase < 0.5) + corner(phase, step) - corner(half-math.Floor(half), step))
	case "saw":
		return 0.8 * (2*phase - 1 - corner(phase, step))
	}
	return math.Sin(2 * math.Pi * phase)
}

func sign(up bool) float64 {
	if up {
		return 1
	}
	return -1
}

// corner rounds the jumps of a wave, which would ring at other pitches than its own.
func corner(phase, step float64) float64 {
	switch {
	case phase < step:
		t := phase / step
		return 2*t - t*t - 1
	case phase > 1-step:
		t := (phase - 1) / step
		return t*t + 2*t + 1
	}
	return 0
}

// speak gives the sound the shape of a mouth.
func (l Layer) speak(s, at float64, i int, throat *[3]resonator) float64 {
	if i%64 == 0 {
		place := at * float64(len(l.Vowels)-1)
		from := min(int(place), max(len(l.Vowels)-2, 0))
		to := min(from+1, len(l.Vowels)-1)
		part := place - float64(from)
		for k := range throat {
			a, b := mouth[l.Vowels[from]][k], mouth[l.Vowels[to]][k]
			throat[k].tune(a+(b-a)*part, [3]float64{90, 120, 180}[k])
		}
	}
	return 2.2*throat[0].ring(s) + 1.4*throat[1].ring(s) + 0.6*throat[2].ring(s) + 0.08*s
}

// resonator lets through what is around a pitch.
type resonator struct{ gain, a1, a2, y1, y2, x1, x2 float64 }

func (r *resonator) tune(pitch, width float64) {
	w := 2 * math.Pi * pitch / rate
	alpha := math.Sin(w) * width / (2 * pitch)
	r.gain, r.a1, r.a2 = alpha/(1+alpha), -2*math.Cos(w)/(1+alpha), (1-alpha)/(1+alpha)
}

func (r *resonator) ring(x float64) float64 {
	y := r.gain*(x-r.x2) - r.a1*r.y1 - r.a2*r.y2
	r.x2, r.x1, r.y2, r.y1 = r.x1, x, r.y1, y
	return y
}

type onePole struct{ y float64 }

func poleFor(pitch float64) float64 { return 1 - math.Exp(-2*math.Pi*min(pitch/rate, 0.5)) }

func (p *onePole) below(x, by float64) float64 {
	p.y += (x - p.y) * by
	return p.y
}

// glide is the value at a moment between 0 and 1. Pitches are heard as ratios.
func glide(values []float64, at float64, ratio bool) float64 {
	if len(values) == 1 {
		return values[0]
	}
	place := at * float64(len(values)-1)
	i := min(int(place), len(values)-2)
	a, b, part := values[i], values[i+1], place-float64(i)
	if ratio {
		return a * math.Pow(b/a, part)
	}
	return a + (b-a)*part
}

func echo(dry []float64, loud float64) []float64 {
	if loud == 0 {
		return dry
	}
	out := make([]float64, len(dry)+int(0.9*loud*rate))
	copy(out, dry)
	for i, late := range []float64{0.031, 0.047, 0.083, 0.127, 0.211, 0.337, 0.541, 0.863} {
		gain, shift := 0.4*loud*math.Pow(0.72, float64(i)), int(late*rate)
		for j, s := range dry {
			if j+shift < len(out) {
				out[j+shift] += s * gain
			}
		}
	}
	return out
}

// finish makes all the noises about as loud, and writes the file.
func finish(samples []float64) Sound {
	top := 1e-9
	for _, s := range samples {
		top = max(top, math.Abs(s))
	}
	energy, sounding := 0.0, 1
	for _, s := range samples {
		if s /= top; math.Abs(s) > 0.02 {
			energy += s * s
			sounding++
		}
	}
	gain := min(peak, most/max(math.Sqrt(energy/float64(sounding)), 1e-9))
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
	levels := make([]float64, len(samples)*Steps/rate+1)
	for i, s := range samples {
		s /= top
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(s*gain*math.MaxInt16)))
		step := i * Steps / rate
		levels[step] = max(levels[step], math.Round(100*math.Abs(s))/100)
	}
	return Sound{WAV: out, Levels: levels, Seconds: float64(len(samples)) / rate}
}
