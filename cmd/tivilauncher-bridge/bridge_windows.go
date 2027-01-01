package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/etw"
	"tivilauncher/internal/fart"
	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/qpc"
	"tivilauncher/internal/remote"
)

const (
	reportQueue = 64
)

type timedReport struct {
	remote.Report
	at time.Duration
}

type bridge struct {
	cfg      remote.Config
	flush    time.Duration
	engine   *remote.Engine
	watch    hookWatch
	log      *slog.Logger
	out      io.Writer  // live output of --diagnose
	diagnose *diagnosis // nil in normal operation
	presses  int        // stop after this many when diagnosing, 0 = never
	last     remote.Button
	hooked   bool                // the source causes wrong keys, which the hook intercepts
	stuck    map[remote.Key]bool // keys whose release Windows refused
}

// releaseRetry is how often to retry a refused key release.
const releaseRetry = 250 * time.Millisecond

// run bridges the remote until ctx ends or something breaks.
func (b *bridge) run(ctx context.Context) error {
	b.engine = remote.NewEngine(b.cfg) // for the diagnosis, even without a source
	for {
		from, err := currentSource()
		if err != nil {
			return err
		}
		if err := b.runFrom(ctx, from); !errors.Is(err, errSourceChanged) {
			return err
		}
		b.log.Warn("choosing again how to read the remote", "reason", errSourceChanged)
	}
}

// runFrom owns the engine: every decision and every injection happens on this
// goroutine, so the hook never waits for anything but a channel.
func (b *bridge) runFrom(ctx context.Context, from source) (err error) {
	b.engine = remote.NewEngine(b.cfg)
	b.watch = hookWatch{}
	b.last = remote.ButtonNone
	b.hooked = from == sourceTrace
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	reports := make(chan timedReport, reportQueue)
	input, err := b.open(from, func(report remote.Report, at time.Duration) {
		select {
		case reports <- timedReport{report, at}:
		case <-ctx.Done():
		}
	})
	if err != nil {
		return err
	}
	defer func() {
		cancel() // unblocks the handler, which Stop waits for
		err = errors.Join(err, input.Stop())
		if session, ok := input.(*etw.Session); ok && session.Panics() > 0 {
			b.log.Error("trace handler panicked", "count", session.Panics())
		}
	}()

	var hook *keyboard.Hook // nil with the driver: nothing to intercept
	if b.hooked {
		if hook, err = keyboard.Install(); err != nil {
			return err
		}
	}
	defer func() { b.shutdown(hook) }() // hook may be replaced below
	changed := make(chan struct{})
	go watchSource(ctx, from, changed)
	proven := false // a button came through

	releaseReady, err := bridgestate.Hold(bridgestate.Ready)
	if err != nil {
		return err
	}
	defer releaseReady()
	b.log.Info("bridge running", "source", from.String(), "flush_interval", b.flush.String())
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		wait := time.Hour
		now := qpc.Now()
		if deadline, ok := b.engine.NextDeadline(); ok {
			wait = max(deadline-now, 0)
		}
		if deadline, ok := b.watch.deadline(); ok {
			wait = min(wait, max(deadline-now, 0))
		}
		if len(b.stuck) > 0 {
			wait = min(wait, releaseRetry)
		}
		timer.Reset(wait)

		select {
		case <-ctx.Done():
			return nil
		case <-changed:
			return errSourceChanged
		case <-input.Done():
			return errors.Join(fmt.Errorf("%s stopped unexpectedly", from), input.Err())
		case <-hookDone(hook):
			return errors.New("keyboard hook stopped unexpectedly")
		case r := <-reports:
			b.handleReport(r)
			if from == sourceFilter && !proven && b.diagnose == nil && r.Button != remote.ButtonNone {
				proven = true
				b.stopTracing()
			}
			if b.diagnose != nil && b.presses > 0 && b.diagnose.total() >= b.presses && r.Button == remote.ButtonNone {
				b.settle(hook)
				return nil
			}
		case g := <-ghosts(hook):
			b.inject(b.engine.HandleGhost(g.GhostKey, g.At, qpc.Now()))
		case <-timer.C:
			b.inject(b.engine.Tick(qpc.Now()))
			b.retryReleases()
			if b.watch.lost(qpc.Now(), b.engine.Stats().GhostsSuppressed) {
				b.log.Warn("no wrong key intercepted for a button that causes one, reinstalling the hook")
				b.drain(hook)
				// Key-ups may have been missed: start from a clean state.
				b.inject(b.engine.ReleaseAll())
				if hook, err = replaceHook(hook); err != nil {
					return err
				}
			}
		}
	}
}

// ghosts and hookDone never deliver anything without a hook.
func ghosts(hook *keyboard.Hook) <-chan keyboard.GhostEvent {
	if hook == nil {
		return nil
	}
	return hook.Events()
}

func hookDone(hook *keyboard.Hook) <-chan struct{} {
	if hook == nil {
		return nil
	}
	return hook.Done()
}

// replaceHook returns the closed hook on failure, so that it stays usable.
func replaceHook(old *keyboard.Hook) (*keyboard.Hook, error) {
	hook, err := keyboard.Install()
	if err != nil {
		return old, err
	}
	return hook, nil
}

func (b *bridge) handleReport(r timedReport) {
	if b.hooked && r.Button.CausesGhost() && (b.cfg.Handle == 0 || r.Handle == b.cfg.Handle) {
		b.watch.expect(qpc.Now()+b.cfg.GhostTimeout+hookGrace, b.engine.Stats().GhostsSuppressed)
	}
	injected := b.inject(b.engine.HandleReport(r.Report, r.at, qpc.Now()))
	pressed := b.pressed(r.Report)
	if pressed {
		_ = fart.TellPressed() // after the key, which matters more
	}
	if b.diagnose == nil {
		return
	}
	latency := qpc.Now() - r.at
	if b.cfg.Handle != 0 && r.Handle != b.cfg.Handle {
		// Possibly a Bluetooth keyboard: name the handle, never the key.
		b.diagnose.otherHIDs++
		fmt.Fprintf(b.out, "ignored a report on handle 0x%04X\n", r.Handle)
		return
	}
	if pressed {
		b.diagnose.press(r.Button, latency, injected)
		fmt.Fprintf(b.out, "%3d  %-12s %9s  handle 0x%04X\n", b.diagnose.total(), r.Button, ms(latency), r.Handle)
	}
}

// pressed reports whether a button of the remote just went down. A button that is held
// may be reported again.
func (b *bridge) pressed(r remote.Report) bool {
	if b.cfg.Handle != 0 && r.Handle != b.cfg.Handle {
		return false
	}
	pressed := r.Button != remote.ButtonNone && r.Button != b.last
	b.last = r.Button
	return pressed
}

// inject reports whether at least one key went down.
func (b *bridge) inject(actions []remote.Action) bool {
	pressed := false
	for _, a := range actions {
		send := keyboard.Send
		if a.Button == remote.ButtonNone {
			send = keyboard.Replay
		}
		if err := send(a.Key, a.Down); err != nil {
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

// retryReleases handles a button released while Windows refuses injection, for
// instance during a UAC prompt. Otherwise its key would stay down.
func (b *bridge) retryReleases() {
	for key := range b.stuck {
		if keyboard.Send(key, false) == nil {
			delete(b.stuck, key)
		}
	}
}

// settle lets the ghost of the last press arrive and be judged.
func (b *bridge) settle(hook *keyboard.Hook) {
	deadline := time.After(b.cfg.GhostTimeout + b.cfg.GhostTolerance)
	for {
		select {
		case g := <-ghosts(hook):
			b.inject(b.engine.HandleGhost(g.GhostKey, g.At, qpc.Now()))
		case <-deadline:
			b.inject(b.engine.Tick(qpc.Now()))
			return
		}
	}
}

// shutdown leaves no key down and loses no keystroke the hook had swallowed.
func (b *bridge) shutdown(hook *keyboard.Hook) {
	b.drain(hook)
	b.inject(b.engine.ReleaseAll())
}

// drain removes the hook, then handles what it had already swallowed.
func (b *bridge) drain(hook *keyboard.Hook) {
	if hook == nil {
		return
	}
	hook.Close()
	for {
		select {
		case g := <-hook.Events():
			b.inject(b.engine.HandleGhost(g.GhostKey, g.At, qpc.Now()))
		default:
			return
		}
	}
}
