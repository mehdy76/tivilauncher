// Package shell runs the launcher in place of the Windows desktop, for one
// account, and brings the desktop back when the launcher cannot run. On Linux it runs
// it in a session of its own, which ends then, back to the login screen.
package shell

import (
	"log/slog"
	"time"
)

// Instance is held as long as a supervisor runs.
const Instance = `Local\TiviLauncherShell`

// ExitDesktop is the launcher's exit code when the user asks for the desktop.
// Any other one, 0 included, means it should not have stopped.
const ExitDesktop = 10

// ExitHung is its exit code when its page stopped working. It takes a minute to
// notice, so these are counted over a longer time.
const ExitHung = 12

// ExitRestart is its exit code when it must start again: a new version is in
// place, or the settings have changed.
const ExitRestart = 11

const (
	maxCrashes  = 3
	crashWindow = time.Minute
	hungWindow  = 10 * time.Minute
)

// Supervise keeps the launcher running, and returns when the desktop must take
// over. sessionEnded waits while Windows closes the session, which normally ends
// this process too, and returns true if that was cancelled.
func Supervise(log *slog.Logger, launch func() (exitCode int, err error), sessionEnded func() bool, now func() time.Time) {
	crashes, hangs := failures{window: crashWindow}, failures{window: hungWindow}
	for {
		code, err := launch()
		switch {
		case sessionEnded():
			log.Info("the session was closing but did not, starting again")
			continue
		case err == nil && code == ExitRestart:
			log.Info("starting again")
			continue
		case err == nil && code == ExitDesktop:
			log.Info("desktop requested")
			return
		}
		log.Error("launcher stopped", "exitCode", code, "error", err)
		kind := &crashes
		if err == nil && code == ExitHung {
			kind = &hangs
		}
		if kind.add(now()) {
			log.Error("launcher keeps stopping, giving up", "times", maxCrashes)
			return
		}
	}
}

type failures struct {
	window time.Duration
	times  []time.Time
}

// add reports whether there were too many within the window.
func (f *failures) add(at time.Time) bool {
	f.times = append(f.times, at)
	if len(f.times) < maxCrashes {
		return false
	}
	f.times = f.times[len(f.times)-maxCrashes:]
	return at.Sub(f.times[0]) <= f.window
}
