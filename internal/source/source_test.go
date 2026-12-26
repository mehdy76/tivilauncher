package source

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

type memory struct {
	mu   sync.Mutex
	data []byte
}

func (m *memory) Load() ([]byte, error)  { m.mu.Lock(); defer m.mu.Unlock(); return m.data, nil }
func (m *memory) Save(data []byte) error { m.mu.Lock(); defer m.mu.Unlock(); m.data = data; return nil }
func (m *memory) Delete() error          { return m.Save(nil) }

// slow renews the session, then hangs until cancelled.
type slow struct{ revoked string }

func (*slow) RequestCode(context.Context) (Code, error)          { return Code{}, ErrRefused }
func (*slow) Redeem(context.Context, Code) (s []byte, err error) { return nil, ErrPending }
func (p *slow) Revoke(_ context.Context, s []byte) error         { p.revoked = string(s); return nil }
func (*slow) Fetch(ctx context.Context, _ []byte, renewed func([]byte)) (string, error) {
	<-ctx.Done()
	renewed([]byte("renewed")) // the worst moment
	return "", ctx.Err()
}

func TestSignOutDuringFetch(t *testing.T) {
	for name, quit := range map[string]bool{"then stay": false, "then quit": true} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p, store := &slow{}, &memory{data: []byte("session")}
				s := New[string](p, store, time.Minute, slog.New(slog.DiscardHandler), func() {})
				ctx, cancel := context.WithCancel(t.Context())
				done := make(chan struct{})
				go func() { s.Run(ctx); close(done) }()
				synctest.Wait()
				if quit {
					cancel() // both at the same time
				}
				s.SignOut()
				synctest.Wait()
				if data, _ := store.Load(); data != nil {
					t.Errorf("still stored: %q", data)
				}
				if s.State().Status != StatusSignedOut || (!quit && p.revoked != "renewed") {
					t.Errorf("status %s, revoked %q", s.State().Status, p.revoked)
				}
				cancel()
				<-done
			})
		})
	}
}
