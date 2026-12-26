package gamepad

import (
	"context"
	"sync"
	"time"
)

// Watcher reads the controllers until its context ends.
type Watcher struct {
	mu     sync.Mutex
	paused bool
	pauses uint          // how many, for a quick Pause and Resume not to go unseen
	wake   chan struct{} // Pause or Resume was called
	done   chan struct{}
}

// Pause makes the watcher stop reading the controllers, while something else
// has the screen. The buttons held get their Release. It does not wait: an event
// already on its way may still arrive.
func (w *Watcher) Pause() {
	w.mu.Lock()
	if !w.paused {
		w.paused = true
		w.pauses++
	}
	w.mu.Unlock()
	w.signal()
}

// Resume undoes Pause. Buttons held at that moment are ignored until released.
// Controllers that came or went meanwhile are reported then.
func (w *Watcher) Resume() {
	w.mu.Lock()
	w.paused = false
	w.mu.Unlock()
	w.signal()
}

// Wait returns once the context has ended and the handler will not run again.
// Do not call it from the handler.
func (w *Watcher) Wait() { <-w.done }

func (w *Watcher) signal() {
	select {
	case w.wake <- struct{}{}:
	default: // one is pending already
	}
}

func watch(ctx context.Context, read source, handler func(Event)) *Watcher {
	w := &Watcher{wake: make(chan struct{}, 1), done: make(chan struct{})}
	go w.run(ctx, &machine{read: read}, handler)
	return w
}

func (w *Watcher) run(ctx context.Context, m *machine, handler func(Event)) {
	defer close(w.done)
	start := time.Now()
	timer := time.NewTimer(0)
	defer timer.Stop()
	var seen uint
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		case <-timer.C:
		}
		w.mu.Lock()
		paused, pauses := w.paused, w.pauses
		w.mu.Unlock()

		var events []Event
		if pauses != seen {
			seen = pauses
			events = m.suspend()
		}
		if paused {
			timer.Stop() // nothing to do until woken
		} else {
			now := time.Since(start)
			events = append(events, m.poll(now)...)
			timer.Reset(m.wait(now))
		}
		for _, event := range events {
			if ctx.Err() != nil {
				return
			}
			handler(event)
		}
	}
}
