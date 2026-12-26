package voice

import (
	"math"
	"slices"
	"time"
)

const (
	frame     = Rate * 30 / 1000 // samples of one measure of the level
	frameTime = 30 * time.Millisecond

	silenceEnd  = int(1200 * time.Millisecond / frameTime) // after speech
	speechStart = int(6 * time.Second / frameTime)         // without any speech
	longest     = int(15 * time.Second / frameTime)
	minSpeech   = int(210 * time.Millisecond / frameTime) // shorter is a click
	settle      = 10                                      // frames before judging anything
	margin      = 10                                      // frames kept around the speech

	// Levels go from 0 to 1. The microphone of a remote can be very quiet,
	// hence the low minimum.
	minLevel    = 0.002
	aboveFloor  = 3.0
	digitalZero = 1e-5
)

// detector finds where the speech is. The noise of the room is what the quietest
// tenth of the recording holds: even somebody who speaks from the first instant
// pauses between syllables. All of it is judged again as it grows, so a wrong
// first impression does not last.
type detector struct {
	sound  []int16
	levels []float64 // of each whole frame
	first  int       // frames with speech, set by judge
	last   int
	count  int
}

// add returns the current level for display, from 0 to 1.
func (d *detector) add(samples []int16) float64 {
	d.sound = append(d.sound, samples...)
	for (len(d.levels)+1)*frame <= len(d.sound) {
		start := len(d.levels) * frame
		d.levels = append(d.levels, rms(d.sound[start:start+frame]))
	}
	d.judge()
	if len(d.levels) == 0 {
		return 0
	}
	return meter(d.levels[len(d.levels)-1])
}

func (d *detector) judge() {
	d.count = 0
	if len(d.levels) < settle {
		return
	}
	limit := max(minLevel, aboveFloor*d.floor())
	for i, level := range d.levels {
		if level < limit {
			continue
		}
		if d.count == 0 {
			d.first = i
		}
		d.last = i
		d.count++
	}
}

func (d *detector) floor() float64 {
	// A microphone that has just opened often gives exact zeros first.
	real := make([]float64, 0, len(d.levels))
	for _, level := range d.levels {
		if level > digitalZero {
			real = append(real, level)
		}
	}
	if len(real) == 0 {
		return 0
	}
	slices.Sort(real)
	return real[len(real)/10]
}

func (d *detector) heard() bool { return d.count >= minSpeech }

func (d *detector) ended() bool {
	n := len(d.levels)
	if n >= longest {
		return true
	}
	if d.heard() {
		return n-1-d.last >= silenceEnd
	}
	return n >= speechStart
}

// speech is the sound without the silence around it, at a comfortable level.
func (d *detector) speech() []int16 {
	start := max(0, d.first-margin) * frame
	end := min(len(d.sound), (d.last+1+margin)*frame)
	return louder(d.sound[start:end])
}

// louder brings the peak near the maximum: what whisper sees depends on it.
func louder(sound []int16) []int16 {
	peak := 1.0
	for _, v := range sound {
		peak = max(peak, math.Abs(float64(v)))
	}
	gain := min(max(1, 0.8*math.MaxInt16/peak), 30)
	out := make([]int16, len(sound))
	for i, v := range sound {
		out[i] = int16(max(math.MinInt16, min(math.MaxInt16, float64(v)*gain)))
	}
	return out
}

func rms(samples []int16) float64 {
	var mean, sum float64
	for _, v := range samples {
		mean += float64(v)
	}
	mean /= float64(len(samples)) // cheap microphones have a constant offset
	for _, v := range samples {
		sum += (float64(v) - mean) * (float64(v) - mean)
	}
	return math.Sqrt(sum/float64(len(samples))) / -math.MinInt16
}

// meter spreads the levels of speech, -55 to -15 dB, over 0 to 1.
func meter(level float64) float64 {
	if level <= 0 {
		return 0
	}
	return max(0, min(1, (20*math.Log10(level)+55)/40))
}
