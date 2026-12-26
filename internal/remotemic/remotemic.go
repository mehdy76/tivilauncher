// Package remotemic records from the microphone of the Bluetooth remote, which
// Windows does not show as a microphone. Nothing is opened, and nothing asked of
// the remote, outside Record.
package remotemic

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

var (
	// ErrAbsent means that no connected remote offers a microphone.
	ErrAbsent = errors.New("no remote with a microphone")
	errSilent = errors.New("the remote gives no sound")
	errMute   = errors.New("the remote does not answer")
)

// packet is a notification of the remote.
type packet struct {
	audio bool // from the audio characteristic, else from the control one
	data  []byte
}

// link is an open connection to the voice service of a remote.
type link interface {
	write(data []byte) error
	packets() <-chan packet // in the order they came
	close()
}

// Source is a voice.Source. Its zero value is ready.
type Source struct {
	Log *slog.Logger
	// WaitPress, if set, is how long to wait for the button instead of opening
	// the microphone at once. Only the probe uses it.
	WaitPress time.Duration
	// Trace, if set, receives everything exchanged: "control", "audio" or
	// "write". For the probe.
	Trace func(kind string, data []byte)

	mu   sync.Mutex // the previous recording may still be closing
	open func(ctx context.Context) (link, error)
	// driver records through it; only the tests change it.
	driver func(ctx context.Context, emit func([]int16)) (lost int, err error)

	startMu sync.Mutex
	early   *headStart
}

// Name tells the launcher which microphone it is.
func (*Source) Name() string { return "remote" }

// Record gives sound at 16 kHz until ctx ends or the button is released. An
// error means that another microphone should be used.
func (s *Source) Record(ctx context.Context, emit func([]int16)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	if s.driver != nil || s.open == nil && s.WaitPress == 0 && s.Trace == nil { // the probe is for the other way
		var err error
		if early := s.claim(); early != nil {
			err = early.give(ctx, emit)
		} else {
			err = s.throughDriver(ctx, emit)
		}
		if !errors.Is(err, ErrAbsent) {
			return err
		}
	}
	open := s.open
	if open == nil {
		open = openLink
	}
	l, err := open(ctx)
	if err != nil {
		return err
	}
	defer l.close()
	r := recording{link: l, limits: usual, emit: emit, waitPress: s.WaitPress, trace: s.Trace}
	err = r.run(ctx)
	if s.Log != nil {
		s.Log.Info("remote microphone", "version", r.session.version, "codec", r.session.codec,
			"samples", r.session.samples, "lost", r.session.lost, "bad", r.session.bad, "err", err)
	}
	return err
}

// recording plays a session over a link, in time.
type recording struct {
	link      link
	limits    limits
	emit      func([]int16)
	waitPress time.Duration
	trace     func(kind string, data []byte)
	session   session
	written   error
}

func (r *recording) write(data []byte) {
	if len(data) == 0 || r.written != nil {
		return
	}
	if r.trace != nil {
		r.trace("write", data)
	}
	r.written = r.link.write(data)
}

func (r *recording) run(ctx context.Context) error {
	s := &r.session
	r.write(capsRequest)
	defer func() {
		// Only what was opened, and did not end by itself.
		if s.opened && !s.ended {
			r.write(s.close())
		}
	}()

	wait := time.NewTimer(r.limits.caps)
	defer wait.Stop()
	extend := time.NewTicker(r.limits.extend)
	defer extend.Stop()
	asked, told := false, false
	for {
		if r.written != nil {
			return r.written
		}
		select {
		case <-ctx.Done():
			return nil
		case <-extend.C:
			if s.streaming {
				r.write(s.extend())
			}
		case <-wait.C:
			if len(r.link.packets()) > 0 {
				wait.Reset(r.limits.idle) // a slow write kept us from reading
				continue
			}
			switch {
			case s.samples > 0:
				return nil // out of reach, or asleep: what was heard counts
			case s.version == 0:
				return errMute
			}
			return errSilent
		case p, ok := <-r.link.packets():
			if !ok {
				return errSilent
			}
			sound := r.take(p)
			if !asked && s.version != 0 && !s.streaming && !s.ended {
				asked = true
				if r.waitPress > 0 {
					wait.Reset(r.waitPress)
				} else if len(s.send) == 0 {
					s.open()
				}
			}
			if len(s.send) > 0 {
				wait.Reset(r.limits.start)
			}
			for _, data := range s.send {
				r.write(data)
			}
			s.send = nil
			if s.streaming && !told {
				told = true
				wait.Reset(r.limits.first)
				r.emit(nil)
			}
			if len(sound) > 0 {
				wait.Reset(r.limits.idle)
				r.emit(sound)
			}
			if s.ended {
				return s.err
			}
		}
	}
}

func (r *recording) take(p packet) []int16 {
	kind := "control"
	if p.audio {
		kind = "audio"
	}
	if r.trace != nil {
		r.trace(kind, p.data)
	}
	if p.audio {
		return r.session.audio(p.data)
	}
	r.session.control(p.data)
	return nil
}
