package twitch

import (
	"context"
	"testing"
	"time"
)

func TestAskToAdd(t *testing.T) {
	const name = `Local\TiviLauncherTwitchAddTest`
	if askToAdd(name) == nil {
		t.Error("asked nobody")
	}
	ctx, cancel := context.WithCancel(t.Context())
	asked, done := make(chan struct{}, 1), make(chan error)
	go func() { done <- onAdd(ctx, name, func() { asked <- struct{}{} }) }()
	for deadline := time.Now().Add(5 * time.Second); askToAdd(name) != nil; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nobody listens")
		}
	}
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Error("not told")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil || len(asked) != 0 {
			t.Errorf("err = %v, asked %d times more", err, len(asked))
		}
	case <-time.After(5 * time.Second):
		t.Error("does not stop")
	}
}
