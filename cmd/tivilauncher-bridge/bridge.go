package main

import (
	"fmt"
	"io"
	"log/slog"
	"time"

	"tivilauncher/internal/remote"
)

const reportQueue = 64

type timedReport struct {
	remote.Report
	at time.Duration
}

type bridge struct {
	platform
	cfg      remote.Config
	flush    time.Duration
	engine   *remote.Engine
	log      *slog.Logger
	out      io.Writer  // live output of --diagnose
	diagnose *diagnosis // nil in normal operation
	presses  int        // stop after this many when diagnosing, 0 = never
	last     remote.Button
	stuck    map[remote.Key]bool // keys whose release the system refused
}

// releaseRetry is how often to retry a refused key release.
const releaseRetry = 250 * time.Millisecond

// inject reports whether at least one key went down.
func (b *bridge) inject(actions []remote.Action) bool {
	pressed := false
	for _, a := range actions {
		if err := b.send(a); err != nil {
			if !a.Down {
				if b.stuck == nil {
					b.stuck = make(map[remote.Key]bool)
				}
				b.stuck[a.Key] = true
			}
			b.log.Error("injection failed", "error", err)
			continue
		}
		delete(b.stuck, a.Key)
		pressed = pressed || a.Down
	}
	return pressed
}

// retryReleases handles a button released while the system refuses injection, as
// Windows does during a UAC prompt. Otherwise its key would stay down.
func (b *bridge) retryReleases() {
	for key := range b.stuck {
		if b.release(key) == nil {
			delete(b.stuck, key)
		}
	}
}

// show counts a press and prints it, with what the system calls it.
func (b *bridge) show(button remote.Button, latency time.Duration, injected bool, origin string) {
	b.diagnose.press(button, latency, injected)
	fmt.Fprintf(b.out, "%3d  %-12s %9s  %s\n", b.diagnose.total(), button, ms(latency), origin)
}

// finished tells whether a diagnosis saw all the presses it was to see.
func (b *bridge) finished(button remote.Button) bool {
	return b.diagnose != nil && b.presses > 0 && b.diagnose.total() >= b.presses && button == remote.ButtonNone
}
