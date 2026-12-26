package main

import (
	"context"
	"log/slog"
	"time"
)

const (
	minBackoff = time.Second
	maxBackoff = 30 * time.Second
	// stableAfter is how long a run must last for the backoff to start over.
	stableAfter = time.Minute
)

// supervise restarts run whenever it fails, until ctx ends or the error is
// permanent. wait returns early when ctx ends.
func supervise(ctx context.Context, log *slog.Logger, run func(context.Context) error,
	permanent func(error) bool, now func() time.Duration, wait func(context.Context, time.Duration)) error {
	backoff := minBackoff
	for {
		started := now()
		err := run(ctx)
		if ctx.Err() != nil || err == nil || permanent(err) {
			return err
		}
		if now()-started >= stableAfter {
			backoff = minBackoff
		}
		log.Error("bridge stopped, restarting", "error", err, "delay", backoff.String())
		wait(ctx, backoff)
		if ctx.Err() != nil {
			return nil
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
