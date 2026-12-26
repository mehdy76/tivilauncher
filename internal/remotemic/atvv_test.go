package remotemic

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

// encoder is the other half of ADPCM, to make up what a remote sends.
type encoder struct{ d decoder }

func (e *encoder) encode(samples []int16) []byte {
	out := make([]byte, 0, len(samples)/2)
	for i := 0; i+1 < len(samples); i += 2 {
		out = append(out, e.nibble(samples[i])<<4|e.nibble(samples[i+1]))
	}
	return out
}

func (e *encoder) nibble(v int16) byte {
	best, closest := byte(0), math.MaxInt
	for n := byte(0); n < 16; n++ {
		try := e.d
		if off := int(try.next(n)) - int(v); max(off, -off) < closest {
			best, closest = n, max(off, -off)
		}
	}
	e.d.next(best)
	return best
}

func tone(n int, rate float64) []int16 {
	out := make([]int16, n)
	for i := range out {
		out[i] = int16(8000 * math.Sin(2*math.Pi*300*float64(i)/rate))
	}
	return out
}

// frames04 cuts a sound into frames of 0.4, from a given number.
func frames04(sound []int16, number uint16) [][]byte {
	var out [][]byte
	var e encoder
	for len(sound) >= 257 {
		e.d.value = int(sound[0])
		f := binary.BigEndian.AppendUint16(nil, number)
		f = append(f, 0)
		f = binary.BigEndian.AppendUint16(f, uint16(sound[0]))
		f = append(f, byte(e.d.index))
		out = append(out, append(f, e.encode(sound[1:257])...))
		sound = sound[257:]
		number++
	}
	return out
}

func far(got, want []int16) int {
	worst := 0
	for i := range min(len(got), len(want)) {
		off := int(got[i]) - int(want[i])
		worst = max(worst, off, -off)
	}
	return worst
}

func caps04(codecs byte) []byte { return []byte{capsResponse, 0, 4, 0, codecs, 0, frame04, 0, 20} }
func caps10() []byte            { return []byte{capsResponse, 1, 0, 3, 3, 0, frame10, 0, 0} }

func TestDecoder(t *testing.T) {
	// Worked out by hand: the steps are 7, 16, 34, then 31.
	var d decoder
	if got := d.decode(nil, []byte{0x7F, 0x08}); !slices.Equal(got, []int16{11, -19, -15, -18}) {
		t.Error(got)
	}
	sound := tone(4000, 16000)
	var e encoder
	d = decoder{}
	if off := far(d.decode(nil, e.encode(sound))[200:], sound[200:]); off > 600 {
		t.Errorf("off by %d", off)
	}
	d.reset(5, 200)
	if d.index != 88 {
		t.Error("index out of the table")
	}
}

func TestCaps(t *testing.T) {
	for _, c := range []struct {
		data    []byte
		version int
		codec   byte
		size    int
	}{
		{caps04(1), version04, codec8k, 134},
		{caps04(3), version04, codec16k, 134},
		{caps10(), version10, codec16k, 120},
		{[]byte{capsResponse, 1, 0, 0, 2, 0, 120}, version10, codec16k, 120}, // swapped
		{[]byte{capsResponse, 1, 0, 1, 3, 0, 0}, version10, codec8k, frame10},
		{[]byte{capsResponse, 0, 4, 0, 1, 0xFF, 0xFF}, version04, codec8k, frame04},
		{[]byte{capsResponse, 1, 0}, 0, 0, 0},
	} {
		var s session
		s.control(c.data)
		if s.version != c.version || s.codec != c.codec || s.frameSize != c.size {
			t.Errorf("% x: version %x, codec %d, size %d", c.data, s.version, s.codec, s.frameSize)
		}
	}
}

func started(caps []byte, start ...byte) *session {
	s := &session{}
	s.control(caps)
	s.control(append([]byte{audioStart}, start...))
	return s
}

func TestFrames04(t *testing.T) {
	sound := tone(257*20, 16000)
	frames := frames04(sound, 65530) // the number starts again on the way

	whole, cut := started(caps04(2)), started(caps04(2))
	var a, b []int16
	for _, f := range frames {
		a = append(a, whole.audio(f)...)
		for piece := range slices.Chunk(f, 20) {
			b = append(b, cut.audio(piece)...)
		}
	}
	if len(a) != len(sound) || far(a[257:], sound[257:]) > 1500 || !slices.Equal(a, b) {
		t.Errorf("%d and %d samples of %d, off by %d", len(a), len(b), len(sound), far(a[257:], sound[257:]))
	}

	lossy := started(caps04(2))
	var c []int16
	for i, f := range frames {
		if i == 5 || i == 6 {
			continue
		}
		c = append(c, lossy.audio(f)...)
		lossy.audio(f) // twice changes nothing
	}
	if lossy.lost != 2 || len(c) != len(sound) || !slices.Equal(a[7*257:], c[7*257:]) {
		t.Errorf("lost %d, %d samples", lossy.lost, len(c))
	}

	// A lost piece spoils its frame only.
	broken := started(caps04(2))
	var d []int16
	for i, f := range frames {
		for j, piece := range slices.Collect(slices.Chunk(f, 20)) {
			if i != 5 || j != 3 {
				d = append(d, broken.audio(piece)...)
			}
		}
	}
	if broken.bad != 1 || broken.lost != 1 || len(d) != len(sound) {
		t.Errorf("bad %d, lost %d, %d samples", broken.bad, broken.lost, len(d))
	}
}

func TestResampling(t *testing.T) {
	sound := tone(257*10, 8000)
	s := started(caps04(1))
	var out []int16
	for _, f := range frames04(sound, 0) {
		out = append(out, s.audio(f)...)
	}
	want := tone(2*len(sound), 16000)
	if len(out) != len(want) || far(out[600:], want[599:]) > 1500 {
		t.Errorf("%d samples, off by %d", len(out), far(out[600:], want[599:]))
	}
}

func TestFrames10(t *testing.T) {
	sound := tone(240*20, 16000)
	var e encoder
	s := started(caps10(), 3, codec16k, 7)
	var out []int16
	for i := range 20 {
		state := e.d
		data := e.encode(sound[240*i : 240*(i+1)])
		if i == 5 {
			continue // lost, and corrected by the next message
		}
		if i == 6 {
			sync := []byte{audioSync, codec16k, 0, 6}
			sync = binary.BigEndian.AppendUint16(sync, uint16(int16(state.value)))
			s.control(append(sync, byte(state.index)))
		}
		out = append(out, s.audio(data)...)
	}
	if off := far(out[5*240:], sound[6*240:]); off > 1500 || len(out) != 19*240 {
		t.Errorf("%d samples, off by %d", len(out), off)
	}
	if !slices.Equal(s.close(), []byte{micClose, 7}) || !slices.Equal(s.extend(), []byte{micExtend, 7}) {
		t.Error("wrong stream")
	}
}

func TestBadMessages(t *testing.T) {
	s := started(caps10(), 3, codec16k, 1)
	for _, data := range [][]byte{nil, {audioSync, 1}, {capsResponse}, {0xEE, 1, 2}} {
		s.control(data)
	}
	if s.audio(nil) != nil || s.audio(make([]byte, maxFrame+1)) != nil || s.bad != 2 || s.ended {
		t.Errorf("%+v", s)
	}
	if (&session{}).audio([]byte{1}) != nil {
		t.Error("sound before the start")
	}
}

// remote is a link to a made up remote: it answers each command.
type remote struct {
	queue   chan packet
	answer  func(r *remote, command []byte)
	written [][]byte
	closed  bool
	fails   bool
}

func (r *remote) write(data []byte) error {
	if r.fails {
		return errors.New("gone")
	}
	r.written = append(r.written, slices.Clone(data))
	r.answer(r, data)
	return nil
}
func (r *remote) packets() <-chan packet { return r.queue }
func (r *remote) close()                 { r.closed = true }
func (r *remote) say(data ...byte)       { r.queue <- packet{data: data} }

func (r *remote) speak(seconds int) {
	var e encoder
	data := e.encode(tone(seconds*16000, 16000))
	for f := range slices.Chunk(data, frame10) {
		r.queue <- packet{audio: true, data: f}
	}
}

func play(ctx context.Context, answer func(*remote, []byte), waitPress time.Duration) (r *remote, opened bool, samples int, err error) {
	r = &remote{queue: make(chan packet, 4096), answer: answer}
	quick := limits{caps: 30 * time.Millisecond, start: 30 * time.Millisecond, first: 30 * time.Millisecond, idle: 30 * time.Millisecond, extend: time.Hour}
	rec := recording{link: r, limits: quick, waitPress: waitPress, emit: func(s []int16) { opened = true; samples += len(s) }}
	err = rec.run(ctx)
	return r, opened, samples, err
}

func TestRecording(t *testing.T) {
	open10 := []byte{micOpen, 0}
	onOpen := func(caps []byte, then func(*remote)) func(*remote, []byte) {
		return func(r *remote, command []byte) {
			switch command[0] {
			case getCaps:
				r.say(caps...)
			case micOpen:
				then(r)
			}
		}
	}
	for _, c := range []struct {
		name    string
		answer  func(*remote, []byte)
		opened  bool
		samples int
		err     error
		written [][]byte
	}{
		{"until the release", onOpen(caps10(), func(r *remote) {
			r.say(audioStart, 0, codec16k, 9)
			r.speak(1)
			r.say(audioStop, 2)
			r.speak(1) // too late
		}), true, 16000, nil, [][]byte{capsRequest, open10}},
		{"out of reach", onOpen(caps10(), func(r *remote) {
			r.say(audioStart, 0, codec16k, 9)
			r.speak(1)
		}), true, 16000, nil, [][]byte{capsRequest, open10, {micClose, 9}}},
		{"version 0.4", onOpen(caps04(1), func(r *remote) {
			r.say(audioStart)
			for _, f := range frames04(tone(257*40, 8000), 0) {
				r.queue <- packet{audio: true, data: f}
			}
			r.say(startSearch)
		}), true, 257 * 80, nil, [][]byte{capsRequest, {micOpen, 0, codec8k}}},
		{"a short press", onOpen(caps10(), func(r *remote) {
			r.say(audioStart, 3, codec16k, 9)
			r.say(audioStop, 2)
		}), true, 0, errReleased, [][]byte{capsRequest, open10}},
		{"opens without sound", onOpen(caps10(), func(r *remote) { r.say(audioStart, 0, codec16k, 9) }),
			true, 0, errSilent, [][]byte{capsRequest, open10, {micClose, 9}}},
		{"does not open", onOpen(caps10(), func(*remote) {}), false, 0, errSilent, [][]byte{capsRequest, open10, {micClose, 0}}},
		{"refuses", onOpen(caps10(), func(r *remote) { r.say(micOpenError, 0x0F, 0x01) }),
			false, 0, errRefused, [][]byte{capsRequest, open10}},
		{"does not answer", func(*remote, []byte) {}, false, 0, errMute, [][]byte{capsRequest}},
		{"already held", func(r *remote, command []byte) {
			if command[0] == getCaps {
				r.say(audioStart, 3, codec16k, 4)
				r.speak(1)
				r.say(audioStop, 2)
			}
		}, true, 16000, nil, [][]byte{capsRequest}},
	} {
		r, opened, samples, err := play(t.Context(), c.answer, 0)
		if opened != c.opened || samples != c.samples || !errors.Is(err, c.err) || (err == nil) != (c.err == nil) {
			t.Errorf("%s: opened %v, %d samples, %v", c.name, opened, samples, err)
		}
		if !slices.EqualFunc(r.written, c.written, slices.Equal) {
			t.Errorf("%s: wrote % x", c.name, r.written)
		}
	}
}

func TestWaitPress(t *testing.T) {
	r, _, samples, err := play(t.Context(), func(r *remote, command []byte) {
		switch command[0] {
		case getCaps:
			r.say(caps10()...)
			time.AfterFunc(80*time.Millisecond, func() { r.say(startSearch) })
		case micOpen:
			r.say(audioStart, 3, codec16k, 1)
			r.speak(1)
			r.say(audioStop, 2)
		}
	}, 5*time.Second)
	if err != nil || samples != 16000 || len(r.written) != 2 {
		t.Errorf("%d samples, %v, wrote % x", samples, err, r.written)
	}
}

func TestSource(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	r := &remote{queue: make(chan packet, 4096), answer: func(r *remote, command []byte) {
		switch command[0] {
		case getCaps:
			r.say(caps10()...)
		case micOpen:
			r.say(audioStart, 0, codec16k, 9)
			r.speak(1)
		}
	}}
	s := &Source{open: func(context.Context) (link, error) { return r, nil }}
	err := s.Record(ctx, func([]int16) { cancel() })
	if err != nil || !r.closed || !slices.Equal(r.written[len(r.written)-1], []byte{micClose, 9}) {
		t.Errorf("%v, closed %v, wrote % x", err, r.closed, r.written)
	}
	if err := s.Record(ctx, nil); err != nil { // already cancelled: opens nothing
		t.Error(err)
	}

	s.open = func(context.Context) (link, error) { return &remote{fails: true}, nil }
	if err := s.Record(t.Context(), nil); err == nil {
		t.Error("no error from a remote that is gone")
	}
	s.open = func(context.Context) (link, error) { return nil, ErrAbsent }
	if err := s.Record(t.Context(), nil); !errors.Is(err, ErrAbsent) {
		t.Error(err)
	}
}
