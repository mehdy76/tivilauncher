// Package cast receives the screen of a phone or of a computer. A receiver is a program
// of its own, that says what happens on its standard output and opens a window while it
// shows something. This package keeps it running and understands it. See docs/cast.md.
package cast

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

// Status is where a receiver stands. The frontend owns the wording.
type Status string

const (
	Off      Status = ""
	Starting Status = "starting"
	Waiting  Status = "waiting" // devices can see it
	Asking   Status = "asking"  // a device wants the code
	Showing  Status = "showing"
	Failed   Status = "failed" // it is tried again by itself
)

// State is mirrored in frontend/src/types.ts. It never names a device.
type State struct {
	Status Status `json:"status"`
	Code   string `json:"code,omitempty"`   // to type on the device, while Asking
	Reason string `json:"reason,omitempty"` // of Failed, one of those below or empty
}

// Why a receiver cannot work.
const (
	ReasonWiFi        = "wifi"        // there is none, or it is off
	ReasonUnsupported = "unsupported" // by the network card
	ReasonBusy        = "busy"        // this PC shows its own screen elsewhere
	ReasonPolicy      = "policy"      // forbidden by whoever manages the PC
)

const (
	// codeTime is how long a code shows: nothing tells that the user gave up.
	codeTime = 90 * time.Second
	// steady is how long a receiver must live for its end not to be a failure.
	steady   = 20 * time.Second
	firstTry = time.Second
	lastTry  = time.Minute
	// longestLine is more than what any of them says at once.
	longestLine = 64 << 10
)

// Program is a receiver: how to start it, and what its lines mean.
type Program struct {
	Exe   string
	Args  []string
	Once  []string // more arguments, for the first start only
	Env   []string // nil for that of this program
	Parse func(line string) (State, bool)
}

// Receiver keeps a program running while it is wanted. Its methods are safe for
// concurrent use.
type Receiver struct {
	log     *slog.Logger
	changed func(State)
	// start runs the program until it ends or ctx does, and gives its output away.
	start func(ctx context.Context, p Program, output func(io.Reader)) error

	mu     sync.Mutex
	wanted *Program
	stop   context.CancelFunc // of what runs, or waits to be tried again
	state  State
	turn   uint64 // of the code, for an old one not to hide a new one
	wake   chan struct{}
}

// New returns a receiver that is off. changed is called without any lock held.
func New(log *slog.Logger, changed func(State)) *Receiver {
	return &Receiver{log: log, changed: changed, start: run, stop: func() {}, wake: make(chan struct{}, 1)}
}

// State returns where it stands.
func (r *Receiver) State() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.state
}

// Set starts a program instead of the one that runs, or none with nil. The caller gives
// it away.
func (r *Receiver) Set(p *Program) {
	r.mu.Lock()
	r.wanted = p
	stop := r.stop
	r.mu.Unlock()
	stop()
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Closed tells that the window has gone.
func (r *Receiver) Closed() {
	if r.State().Status == Showing {
		r.tell(State{Status: Waiting})
	}
}

// Run keeps the program running until ctx ends.
func (r *Receiver) Run(ctx context.Context) {
	delay := firstTry
	for ctx.Err() == nil {
		turn, stop := context.WithCancel(ctx)
		r.mu.Lock()
		p, once := r.wanted, []string(nil)
		if p != nil {
			once, p.Once = p.Once, nil
		}
		r.stop = stop
		r.mu.Unlock()
		if p == nil {
			delay = firstTry
			r.tell(State{})
			select {
			case <-r.wake:
			case <-ctx.Done():
			}
			stop()
			continue
		}
		if r.State().Status != Failed { // which stays until it works
			r.tell(State{Status: Starting})
		}
		started := time.Now()
		program := *p
		program.Args = slices.Concat(p.Args, once)
		err := r.start(turn, program, r.read)
		if turn.Err() == nil {
			state, lived := r.State(), time.Since(started) >= steady
			r.log.Info("the receiver ended", "after", time.Since(started).String(), "error", err)
			switch {
			case state.Status == Failed: // it said why
			case lived || state.Status == Showing:
				r.tell(State{Status: Starting}) // its window was closed
			default:
				r.tell(State{Status: Failed})
			}
			if lived || state.Status == Showing {
				delay = firstTry
			}
			select {
			case <-time.After(delay):
			case <-turn.Done():
			}
			delay = min(2*delay, lastTry)
		} else {
			delay = firstTry
			r.tell(State{})
		}
		stop()
	}
	r.tell(State{})
}

func (r *Receiver) read(output io.Reader) {
	lines := bufio.NewScanner(output)
	lines.Buffer(nil, longestLine)
	lines.Split(splitLines)
	for lines.Scan() {
		r.mu.Lock()
		p := r.wanted
		r.mu.Unlock()
		if p == nil {
			continue
		}
		if state, ok := p.Parse(strings.TrimSpace(lines.Text())); ok {
			r.tell(state)
		}
	}
	_, _ = io.Copy(io.Discard, output) // after a line too long: it must not wait for us
}

// splitLines also ends a line where UxPlay goes back to write over it, as it does each
// second for the progress of the music.
func splitLines(data []byte, atEnd bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEnd && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func (r *Receiver) tell(state State) {
	r.mu.Lock()
	same := r.state == state
	r.state = state
	if state.Status == Asking {
		r.turn++
		turn := r.turn
		time.AfterFunc(codeTime, func() {
			r.mu.Lock()
			over := r.turn == turn && r.state.Status == Asking
			r.mu.Unlock()
			if over {
				r.tell(State{Status: Waiting})
			}
		})
	}
	r.mu.Unlock()
	if !same {
		r.changed(state)
	}
}

// Say makes the receiver say something, as its program would: for the tests of others.
func (r *Receiver) Say(state State) { r.tell(state) }
