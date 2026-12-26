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
	stuck    map[remote.Key]bool // keys whose release Windows refused
}

// releaseRetry is how often to retry a refused key release.
const releaseRetry = 250 * time.Millisecond

// run bridges the remote until ctx ends or something breaks. It owns the engine: every decision and every injection happens on this
// goroutine, so the hook never waits for anything but a channel.
func (b *bridge) run(ctx context.Context) (err error) {
	b.engine = remote.NewEngine(b.cfg)
	b.watch = hookWatch{}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	reports := make(chan timedReport, reportQueue)
	session, err := etw.Start(bridgestate.TraceSession, etw.BthPort, b.flush, func(payload []byte, at time.Duration) {
		report, ok := remote.ParseNotification(payload)
		if !ok {
			return
		}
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
		err = errors.Join(err, session.Stop())
		if n := session.Panics(); n > 0 {
			b.log.Error("trace handler panicked", "count", n)
		}
	}()

	hook, err := keyboard.Install()
	if err != nil {
		return err
	}
	defer func() { b.shutdown(hook) }() // hook may be replaced below

	releaseReady, err := bridgestate.Hold(bridgestate.Ready)
	if err != nil {
		return err
	}
	defer releaseReady()
	b.log.Info("bridge running", "flush_interval", b.flush.String())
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
		case <-session.Done():
			return errors.Join(errors.New("bluetooth trace stopped unexpectedly"), session.Err())
		case <-hook.Done():
			return errors.New("keyboard hook stopped unexpectedly")
		case r := <-reports:
			b.handleReport(r)
			if b.diagnose != nil && b.presses > 0 && b.diagnose.total() >= b.presses && r.Button == remote.ButtonNone {
				b.settle(hook)
				return nil
			}
		case g := <-hook.Events():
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

// replaceHook returns the closed hook on failure, so that it stays usable.
func replaceHook(old *keyboard.Hook) (*keyboard.Hook, error) {
	hook, err := keyboard.Install()
	if err != nil {
		return old, err
	}
	return hook, nil
}

func (b *bridge) handleReport(r timedReport) {
	if r.Button.CausesGhost() && (b.cfg.Handle == 0 || r.Handle == b.cfg.Handle) {
		b.watch.expect(qpc.Now()+b.cfg.GhostTimeout+hookGrace, b.engine.Stats().GhostsSuppressed)
	}
	injected := b.inject(b.engine.HandleReport(r.Report, r.at, qpc.Now()))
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
	if r.Button != remote.ButtonNone && r.Button != b.last {
		b.diagnose.press(r.Button, latency, injected)
		fmt.Fprintf(b.out, "%3d  %-12s %9s  handle 0x%04X\n", b.diagnose.total(), r.Button, ms(latency), r.Handle)
	}
	b.last = r.Button
}

// inject reports whether at least one key went down.
func (b *bridge) inject(actions []remote.Action) bool {
	pressed := false
	for _, a := range actions {
		if err := keyboard.Send(a.Key, a.Down); err != nil {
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
		case g := <-hook.Events():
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
