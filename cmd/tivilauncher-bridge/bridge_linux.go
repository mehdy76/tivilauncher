package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/evdev"
	"tivilauncher/internal/remote"
)

// platform is the part of a bridge that only exists on Linux.
type platform struct {
	keys    typist
	options evdev.Options             // only the tests change them
	typing  func() (typist, error)    // the same
	bluez   func(address string) bool // the same
}

// typist is an evdev.Keyboard.
type typist interface {
	Send(key remote.Key, value int32) error
	Close()
}

func now() time.Duration { return evdev.Now() }

func newKeyboard() (typist, error) {
	keyboard, err := evdev.NewKeyboard()
	if err != nil {
		return nil, err // not a typist that holds nil
	}
	return keyboard, nil
}

// run bridges the remote until ctx ends or something breaks. The remote may be absent or
// asleep. It owns the engine: every decision and every injection happens on this goroutine.
func (b *bridge) run(ctx context.Context) (err error) {
	b.engine = remote.NewEngine(b.cfg)
	typing := b.typing
	if typing == nil {
		typing = newKeyboard
	}
	// Made once for all, as X11 takes a moment to see a keyboard: too long for the first
	// button after a sleep of the remote.
	if b.keys, err = typing(); err != nil {
		return err
	}
	defer b.keys.Close()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	presses := make(chan press, reportQueue)
	failed := make(chan error, 1)
	options := b.options
	options.Take = func(d *evdev.Device) *evdev.Handler { return b.take(ctx, d, presses, failed) }
	devices, err := evdev.Follow(options)
	if err != nil {
		return err
	}
	defer func() {
		cancel() // unblocks the handlers, which Stop waits for
		err = errors.Join(err, devices.Stop())
	}()
	defer func() { b.inject(b.engine.ReleaseAll()) }()

	releaseReady, err := bridgestate.Hold(bridgestate.Ready)
	if err != nil {
		return err
	}
	defer releaseReady()
	b.log.Info("bridge running", "source", "evdev")
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		wait := time.Hour
		if deadline, ok := b.engine.NextDeadline(); ok {
			wait = max(deadline-now(), 0)
		}
		if len(b.stuck) > 0 {
			wait = min(wait, releaseRetry)
		}
		timer.Reset(wait)

		select {
		case <-ctx.Done():
			return nil
		case err := <-failed:
			return err
		case <-devices.Done():
			return errors.Join(errors.New("the devices cannot be followed any more"), devices.Err())
		case p := <-presses:
			b.handlePress(p)
			if !p.unknown && b.finished(p.Button) {
				return nil
			}
		case <-timer.C:
			b.inject(b.engine.Tick(now()))
			b.retryReleases()
		}
	}
}

// take keeps the remote for the bridge alone, and leaves any other device.
func (b *bridge) take(ctx context.Context, d *evdev.Device, presses chan<- press, failed chan<- error) *evdev.Handler {
	known := b.bluez
	if known == nil {
		known = bluezKnows
	}
	if !d.Keys.Has(buttons[0].code) || !isRemote(d.Info) && (!unnamed(d.Info) || !known(d.Unique)) {
		return nil
	}
	if err := d.Grab(); err != nil {
		select {
		case failed <- err: // to start again soon: its keys would act twice
		default:
		}
		return nil
	}
	b.log.Info("remote found", "device", d.Path)
	deliver := func(p press) {
		p.Handle = b.cfg.Handle // not known here, and only the remote is heard
		select {
		case presses <- p:
		case <-ctx.Done():
		}
	}
	var decoder decoder
	refresh := func() {
		if held, err := d.Held(); err == nil {
			deliver(decoder.state(held))
		}
	}
	refresh()
	return &evdev.Handler{
		Frame: func(f evdev.Frame) {
			if f.Dropped {
				refresh()
				return
			}
			for _, p := range decoder.frame(f.Events) {
				deliver(p)
			}
		},
		Lost: func() {
			if ctx.Err() == nil {
				b.log.Info("remote gone", "device", d.Path)
			}
			deliver(press{lost: true})
		},
	}
}

func (b *bridge) handlePress(p press) {
	switch {
	case p.lost:
		// Its release will never come. A button still undecided sends nothing.
		b.inject(b.engine.ReleaseAll())
		b.last = remote.ButtonNone
		return
	case p.unknown:
		if b.diagnose != nil {
			b.diagnose.otherHIDs++
			fmt.Fprintf(b.out, "unknown key: usage 0x%05X, code %d\n", p.usage, p.code)
		}
		return
	}
	injected := b.inject(b.engine.HandleReport(p.Report, p.at, now()))
	if b.diagnose != nil && p.Button != remote.ButtonNone && p.Button != b.last {
		b.show(p.Button, now()-p.at, injected, fmt.Sprintf("usage 0x%05X, code %d", p.usage, p.code))
	}
	b.last = p.Button
}

func (b *bridge) send(a remote.Action) error {
	value := int32(evdev.Released)
	switch {
	case a.Repeat:
		value = evdev.Repeated
	case a.Down:
		value = evdev.Pressed
	}
	return b.keys.Send(a.Key, value)
}

func (b *bridge) release(key remote.Key) error { return b.keys.Send(key, evdev.Released) }
