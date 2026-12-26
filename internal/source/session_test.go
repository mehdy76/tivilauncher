package source

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// expiring has sessions that expire, and counts how often it renews them.
type expiring struct {
	mu      sync.Mutex
	renewed int
	refusal error
}

func (*expiring) RequestCode(context.Context) (Code, error)          { return Code{}, ErrRefused }
func (*expiring) Redeem(context.Context, Code) (s []byte, err error) { return nil, ErrPending }
func (*expiring) Revoke(context.Context, []byte) error               { return nil }
func (*expiring) Fetch(context.Context, []byte, func([]byte)) (string, error) {
	return "", nil
}

func (p *expiring) Renew(context.Context, []byte) ([]byte, error) {
	time.Sleep(time.Second)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.renewed++
	return []byte("new"), p.refusal
}

func running(t *testing.T, p Provider[string], store Store) *Service[string] {
	s := New(p, store, time.Hour, slog.New(slog.DiscardHandler), func() {})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	synctest.Wait()
	return s
}

func TestDo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p, store := &expiring{}, &memory{data: []byte("old")}
		s := running(t, p, store)
		var group sync.WaitGroup
		for range 5 {
			group.Go(func() {
				err := s.Do(context.Background(), func(_ context.Context, session []byte) error {
					if string(session) == "old" {
						return ErrExpired
					}
					if saved, _ := store.Load(); string(saved) != string(session) {
						t.Error("used before being saved")
					}
					return nil
				})
				if err != nil {
					t.Error(err)
				}
			})
		}
		group.Wait()
		if p.renewed != 1 {
			t.Errorf("renewed %d times", p.renewed)
		}

		// Still expired after a renewal: no endless loop.
		calls := 0
		err := s.Do(t.Context(), func(context.Context, []byte) error { calls++; return ErrExpired })
		if !errors.Is(err, ErrExpired) || calls != 2 {
			t.Errorf("%d calls, %v", calls, err)
		}
	})
}

func TestDoWhenTheSessionIsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store := &memory{data: []byte("old")}
		s := running(t, &expiring{refusal: ErrSessionOver}, store)
		err := s.Do(t.Context(), func(context.Context, []byte) error { return ErrExpired })
		if !errors.Is(err, ErrSessionOver) {
			t.Errorf("error = %v", err)
		}
		synctest.Wait()
	})
}

func TestDoWithoutAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := running(t, &expiring{}, &memory{})
		err := s.Do(t.Context(), func(context.Context, []byte) error {
			t.Error("called without a session")
			return nil
		})
		if !errors.Is(err, ErrSignedOut) {
			t.Errorf("error = %v", err)
		}
	})
}
