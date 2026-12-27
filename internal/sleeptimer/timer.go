// Package sleeptimer puts the TV to sleep after a while. It knows nothing of
// Windows: the launcher gives it the clock, the volume and what to do at the end.
package sleeptimer

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"
)

const (
	// Longest is the longest delay that can be chosen, in minutes.
	Longest = 180
	// warnAt is when the notice shows and the volume starts to go down.
	warnAt = time.Minute
	// lowest is the part of the volume that is left at the very end.
	lowest = 0.2
	// gap between two ticks says that the PC slept: the timer is from before.
	gap = 30 * time.Second
	// tries to give the volume back: after waking, the output may take a while.
	tries = 30
)

// Volume is that of the PC, from 0 to 1. SetLevel leaves a muted PC muted.
type Volume interface {
	Level() (float32, error)
	SetLevel(level float32) error
}

// State is what the page shows. It is mirrored in frontend/src/types.ts.
type State struct {
	Minutes int  `json:"minutes"` // left, rounded up; 0 without a timer
	Warning bool `json:"warning"` // the last minute, until the notice is closed
}

// Timer counts down to the end. The zero value is not usable: see New.
type Timer struct {
	now    func() time.Time
	volume Volume
	end    func() // puts the PC to sleep, and returns once it is awake
	change func() // the state is not what it was
	log    *slog.Logger

	mu       sync.Mutex
	deadline time.Time // zero without a timer
	last     time.Time // tick
	closed   bool      // the notice
	from     float32   // the volume before it went down, 0 if it did not
	set      float32   // the one last asked for
	hands    bool      // somebody else changed it: it is theirs
	owed     float32   // to give back, 0 for none
	left     int       // tries to give it back
}

// New makes a timer. now is the clock of the wall.
func New(now func() time.Time, volume Volume, end, change func(), log *slog.Logger) *Timer {
	return &Timer{now: now, volume: volume, end: end, change: change, log: log}
}

// clock is the time of the wall: the other one of Go stops while the PC sleeps.
func (t *Timer) clock() time.Time { return t.now().Round(0) }

// Set chooses in how many minutes the PC sleeps, from now. 0 stops the timer,
// and gives the volume back if it went down.
func (t *Timer) Set(minutes int) error {
	if minutes < 0 || minutes > Longest {
		return fmt.Errorf("sleep timer: %d minutes is outside 0-%d", minutes, Longest)
	}
	t.mu.Lock()
	t.restore()
	t.deadline, t.closed, t.hands = time.Time{}, false, false
	if minutes > 0 {
		t.last = t.clock()
		t.deadline = t.last.Add(time.Duration(minutes) * time.Minute)
	}
	t.mu.Unlock()
	t.change()
	return nil
}

// Dismiss closes the notice of the last minute. The timer goes on.
func (t *Timer) Dismiss() {
	t.mu.Lock()
	t.closed = true
	t.mu.Unlock()
	t.change()
}

// Take stops the timer for a sleep that starts now. The volume stays down until
// the function that it returns is called, once the PC is awake: else it would
// jump up over what still plays.
func (t *Timer) Take() (awake func()) {
	t.mu.Lock()
	from := t.from
	t.from, t.deadline, t.closed, t.hands = 0, time.Time{}, false, false
	t.mu.Unlock()
	t.change()
	return func() {
		if from == 0 {
			return
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		t.owed, t.left = from, tries
		t.pay()
	}
}

// State tells what is left.
func (t *Timer) State() State {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state()
}

func (t *Timer) state() State {
	if t.deadline.IsZero() {
		return State{}
	}
	left := max(t.deadline.Sub(t.clock()), time.Second)
	return State{Minutes: int(math.Ceil(left.Minutes())), Warning: left <= warnAt && !t.closed}
}

// Run ticks until ctx ends, and then gives the volume back.
func (t *Timer) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = t.Set(0)
			return
		case <-ticker.C:
			t.Tick()
		}
	}
}

// Tick looks at the clock. At the end it sleeps, and returns once awake.
func (t *Timer) Tick() {
	t.mu.Lock()
	t.pay()
	if t.deadline.IsZero() {
		t.mu.Unlock()
		return
	}
	now, before := t.clock(), t.state()
	since, left := now.Sub(t.last), t.deadline.Sub(now)
	t.last = now
	switch {
	case since > gap || left < -gap:
		// The PC slept by other means: an old timer must not put it back to sleep.
		t.log.Info("sleep timer forgotten", "after", since.String())
		t.restore()
		t.deadline = time.Time{}
		t.mu.Unlock()
		t.change()
		return
	case left <= 0:
		t.mu.Unlock()
		awake := t.Take()
		t.end()
		awake()
		return
	case left <= warnAt:
		t.fade(left)
	}
	changed := t.state() != before
	t.mu.Unlock()
	if changed {
		t.change()
	}
}

// fade lowers the volume, little by little. It gives up as soon as somebody else
// changes it: their choice stays.
func (t *Timer) fade(left time.Duration) {
	level, err := t.volume.Level()
	if err != nil || t.hands {
		return
	}
	switch {
	case t.from == 0:
		t.from, t.set = level, level
	case !same(level, t.set):
		t.from, t.hands = 0, true
		return
	}
	next := t.from * float32(lowest+(1-lowest)*left.Seconds()/warnAt.Seconds())
	if next >= level {
		return
	}
	if err := t.volume.SetLevel(next); err != nil {
		t.log.Warn("cannot lower the volume", "error", err)
		return
	}
	t.set = next
}

// restore gives the volume back, unless it was changed meanwhile.
func (t *Timer) restore() {
	from := t.from
	t.from = 0
	if from == 0 {
		return
	}
	if level, err := t.volume.Level(); err == nil && !same(level, t.set) {
		return
	}
	t.owed, t.left = from, tries
	t.pay()
}

// pay tries to give the volume back.
func (t *Timer) pay() {
	if t.owed == 0 {
		return
	}
	err := t.volume.SetLevel(t.owed)
	if t.left--; err == nil || t.left <= 0 {
		if err != nil {
			t.log.Warn("cannot give the volume back", "error", err)
		}
		t.owed = 0
	}
}

// same allows for the rounding of Windows.
func same(a, b float32) bool { return math.Abs(float64(a-b)) < 0.015 }
