package main

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
)

func TestSuperviseBacksOffAndRecovers(t *testing.T) {
	var clock time.Duration
	var waits []time.Duration
	runs := 0
	fatal := errors.New("fatal")
	err := supervise(context.Background(), slog.New(slog.DiscardHandler),
		func(context.Context) error {
			runs++
			switch runs {
			case 8:
				clock += stableAfter
			case 10:
				return fatal
			}
			return errors.New("trace stopped")
		},
		func(err error) bool { return errors.Is(err, fatal) },
		func() time.Duration { return clock },
		func(_ context.Context, d time.Duration) { waits = append(waits, d/time.Second) })
	if !errors.Is(err, fatal) {
		t.Errorf("err = %v", err)
	}
	if want := []time.Duration{1, 2, 4, 8, 16, 30, 30, 1, 2}; !slices.Equal(waits, want) {
		t.Errorf("waits = %v, want %v", waits, want)
	}
}

func TestSuperviseStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	err := supervise(ctx, slog.New(slog.DiscardHandler),
		func(context.Context) error { return errors.New("trace stopped") },
		func(error) bool { return false },
		func() time.Duration { return 0 },
		func(context.Context, time.Duration) { cancel() })
	if err != nil {
		t.Errorf("err = %v", err)
	}
}
