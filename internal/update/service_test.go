package update

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// turn is taken by whoever uses what the test and the service share. It shows the
// race detector the order that the fake clock imposes.
var turn sync.Mutex

type fakeReleases struct {
	version string
	err     error
	checks  int
}

func (f *fakeReleases) latest(context.Context) (Manifest, []byte, error) {
	turn.Lock()
	defer turn.Unlock()
	f.checks++
	return Manifest{Version: f.version}, nil, f.err
}
func (f *fakeReleases) fetch(context.Context, Manifest, []byte) error { return nil }
func (f *fakeReleases) notes(_ context.Context, version string) (Notes, error) {
	return Notes{"fr": {version}}, nil
}
func (f *fakeReleases) clean() {}

type fixture struct {
	*Service
	releases  *fakeReleases
	quiet     bool
	manual    bool
	refuse    error
	installed []time.Duration
	restarts  int
}

func start(t *testing.T, version string, last Result) *fixture {
	t.Helper()
	previous := Version
	Version = "1.0.0"
	f := &fixture{releases: &fakeReleases{version: version}, quiet: true}
	began := time.Now()
	f.Service = New("", last, Host{
		Changed: func() {}, KeepAwake: func() {},
		Quiet:     func() bool { turn.Lock(); defer turn.Unlock(); return f.quiet },
		Automatic: func() bool { turn.Lock(); defer turn.Unlock(); return !f.manual },
		Install: func(context.Context, string) error {
			turn.Lock()
			defer turn.Unlock()
			f.installed = append(f.installed, time.Since(began))
			return f.refuse
		},
		Restart: func() { turn.Lock(); defer turn.Unlock(); f.restarts++ },
	}, slog.New(slog.DiscardHandler))
	f.Service.releases = f.releases
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done; Version = previous })
	return f
}

// wait lets time pass, plus what is needed for the last tick.
func wait(d time.Duration) {
	turn.Lock()
	turn.Unlock() //nolint:staticcheck // only for the order
	time.Sleep(d + time.Second)
	synctest.Wait()
}

func TestInstallsWhenQuiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := start(t, "1.1.0", Result{})
		wait(20 * time.Minute)
		f.quiet = false // somebody watches something
		wait(5 * time.Minute)
		if s := f.State(); s.Status != StatusReady || s.Available != "1.1.0" || len(f.installed) != 0 {
			t.Fatalf("state %+v, installed %v", s, f.installed)
		}
		f.quiet = true
		wait(28 * time.Minute)
		if len(f.installed) != 0 {
			t.Fatal("the quiet time did not start over")
		}
		wait(3 * time.Minute)
		if len(f.installed) != 1 || f.restarts != 1 {
			t.Errorf("installed %v, restarts %d", f.installed, f.restarts)
		}
	})
}

func TestAsksWhenNotAutomatic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := start(t, "1.1.0", Result{})
		f.manual = true
		wait(48 * time.Hour)
		if s := f.State(); s.Status != StatusReady || len(s.Notes["fr"]) != 1 || s.Notes["fr"][0] != "1.1.0" || len(f.installed) != 0 {
			t.Fatalf("state %+v, installed %v", s, f.installed)
		}
		f.Continue()
		synctest.Wait()
		if f.restarts != 1 {
			t.Error("the user cannot install it")
		}
	})
}

func TestFailedInstallation(t *testing.T) {
	for name, last := range map[string]Result{"now": {}, "last time": {Version: "1.1.0", Error: "x"}} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := start(t, "1.1.0", last)
				f.refuse = errors.New("x")
				wait(48 * time.Hour)
				automatic := 1
				if last.Error != "" {
					automatic = 0
				}
				if len(f.installed) != automatic || f.restarts != 0 || f.State().Status != StatusFailed {
					t.Fatalf("installed %v, state %+v", f.installed, f.State())
				}
				f.Continue() // the user may insist
				synctest.Wait()
				if len(f.installed) != automatic+1 {
					t.Error("the user cannot try again")
				}
				f.refuse, f.releases.version = nil, "1.2.0" // a fixed release
				wait(25 * time.Hour)
				if f.restarts == 0 {
					t.Error("the next release was not installed")
				}
			})
		})
	}
}

func TestChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := start(t, "1.0.0", Result{})
		wait(23 * time.Hour)
		if f.releases.checks != 1 || f.State().Status != StatusCurrent {
			t.Errorf("checks %d, state %+v", f.releases.checks, f.State())
		}
		f.releases.err = errors.New("offline")
		f.Continue()
		synctest.Wait()
		if f.releases.checks != 2 || f.State().Status != StatusOffline {
			t.Errorf("checks %d, state %+v", f.releases.checks, f.State())
		}
		wait(2*time.Hour + 5*time.Minute)
		if f.releases.checks != 4 {
			t.Errorf("checks %d after two more hours", f.releases.checks)
		}
	})
}

func TestDevelopmentBuildNeverUpdates(t *testing.T) {
	s := New("", Result{}, Host{}, slog.New(slog.DiscardHandler))
	s.Run(context.Background()) // returns at once
	if s.State().Status != StatusOff {
		t.Errorf("state %+v", s.State())
	}
}
