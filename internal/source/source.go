// Package source follows an account of an online service: it signs in with a
// code confirmed on a phone, keeps the session, and refreshes what is on offer.
package source

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"time"
)

// Status is where the connection to the service stands.
type Status string

const (
	StatusUnconfigured Status = "unconfigured" // a setting is missing
	StatusSignedOut    Status = "signed-out"
	StatusLoading      Status = "loading"
	StatusCode         Status = "code"    // waiting for the user to confirm a code
	StatusReady        Status = "ready"   // Items are up to date
	StatusOffline      Status = "offline" // unreachable; Items may be old
	StatusRefused      Status = "refused" // the service does not allow signing in, or reading
)

// State is what the interface shows.
type State[T any] struct {
	Status Status `json:"status"`
	Code   string `json:"code"`
	URL    string `json:"url"` // where to confirm the code
	Items  T      `json:"items"`
}

// Code is a sign-in in progress. Secret must never be logged.
type Code struct {
	User     string
	URL      string
	Secret   string
	Expires  time.Duration
	Interval time.Duration // how often to ask whether it is confirmed
}

// What a Provider reports. Any other error is taken as temporary.
var (
	ErrPending     = errors.New("waiting for the user")
	ErrSlowDown    = errors.New("asked too often")
	ErrCodeExpired = errors.New("the code is no longer valid")
	// ErrRefused, from Fetch, means that something has to be allowed first.
	ErrRefused     = errors.New("not allowed")
	ErrSessionOver = errors.New("the user must sign in again")
	// ErrExpired asks for the session to be renewed, by a Renewer.
	ErrExpired = errors.New("the session has expired")
)

// ErrSignedOut is given by Do when there is no account, or no longer one.
var ErrSignedOut = errors.New("signed out")

// Provider speaks to one service. Its methods are never called concurrently,
// except by what is given to Do, and Renew. Sessions are opaque, and must never
// be logged.
type Provider[T any] interface {
	RequestCode(ctx context.Context) (Code, error)
	// Redeem returns a session, or ErrPending until the code is confirmed.
	Redeem(ctx context.Context, code Code) (session []byte, err error)
	// Fetch calls renewed whenever the service replaces the session.
	Fetch(ctx context.Context, session []byte, renewed func(session []byte)) (T, error)
	Revoke(ctx context.Context, session []byte) error
}

// Renewer is a Provider whose sessions expire. When Fetch, or what is given to
// Do, reports ErrExpired, Renew is called and the work is done once more.
type Renewer interface {
	// Renew trades a session for a new one, or returns ErrSessionOver. It must
	// not give up half-way when ctx ends if that would lose both.
	Renew(ctx context.Context, session []byte) ([]byte, error)
}

// Store keeps the session. Load returns nil when there is none.
type Store interface {
	Load() ([]byte, error)
	Save(data []byte) error
	Delete() error
}

const (
	retryInterval   = 15 * time.Second
	minPollInterval = time.Second
	revokeTimeout   = 5 * time.Second
)

// Service follows one account. Its methods are safe for concurrent use.
type Service[T any] struct {
	provider Provider[T] // nil when a setting is missing
	store    Store
	log      *slog.Logger
	interval time.Duration
	changed  func()

	wake chan struct{} // look again now

	mu      sync.Mutex
	state   State[T]
	wanted  bool               // the user is on the screen of the service
	signOut bool               // asked, not done yet
	leave   context.CancelFunc // abandons a sign-in

	account    context.Context // ends when the user signs out
	endAccount context.CancelFunc

	// turn is held to use the fields below, and during a whole renewal: a session
	// that can be renewed only once must not be renewed twice. It is a channel
	// because waiting for it can be abandoned.
	turn    chan struct{}
	session []byte
	unsaved bool
}

// New returns a service that does nothing until Run is called. A nil provider
// means that a setting is missing. changed is called, without any lock held,
// after every change of State.
func New[T any](provider Provider[T], store Store, interval time.Duration, log *slog.Logger, changed func()) *Service[T] {
	s := &Service[T]{
		provider: provider, store: store, interval: interval, log: log, changed: changed,
		wake: make(chan struct{}, 1), turn: make(chan struct{}, 1),
	}
	s.account, s.endAccount = context.WithCancel(context.Background()) //nolint:gosec // SignOut ends it
	s.state.Status = StatusLoading
	if provider == nil {
		s.state.Status = StatusUnconfigured
	}
	return s
}

// State returns the current state. Its Items must not be modified.
func (s *Service[T]) State() State[T] {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Enter tells that the screen of the service is shown: it starts a sign-in if
// needed, and refreshes the items.
func (s *Service[T]) Enter() {
	s.mu.Lock()
	s.wanted = true
	s.mu.Unlock()
	s.Refresh()
}

// Leave tells that the screen is gone. A sign-in in progress is abandoned.
func (s *Service[T]) Leave() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wanted = false
	if s.leave != nil {
		s.leave()
	}
}

// Refresh looks again without waiting for the next time.
func (s *Service[T]) Refresh() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// SignOut forgets the account. It shows at once, even if the service is slow.
func (s *Service[T]) SignOut() {
	s.mu.Lock()
	if s.provider == nil || s.state.Status == StatusSignedOut {
		s.mu.Unlock()
		return
	}
	s.signOut = true
	s.endAccount()
	s.state = State[T]{Status: StatusSignedOut}
	s.mu.Unlock()
	// Not left to Run alone: the program may be killed first.
	s.erase()
	s.changed()
	s.Refresh()
}

// Run works until ctx ends.
func (s *Service[T]) Run(ctx context.Context) {
	if s.provider == nil {
		return
	}
	s.load()
	defer s.close()
	for ctx.Err() == nil {
		if s.signOutAsked() {
			s.revoke(ctx)
		}
		if !s.hasSession() {
			s.signIn(ctx)
			continue
		}
		wait := s.interval
		items, err := s.fetch(ctx)
		switch {
		case s.signOutAsked():
			continue
		case err == nil:
			s.set(State[T]{Status: StatusReady, Items: items})
		case errors.Is(err, ErrSessionOver):
			s.log.Warn("session ended", "error", err)
			s.lock()
			s.forget()
			s.unlock()
			continue
		case errors.Is(err, ErrRefused):
			s.log.Warn("the service refuses", "error", err)
			s.set(State[T]{Status: StatusRefused, Items: s.State().Items})
		case ctx.Err() == nil:
			s.log.Warn("service unreachable", "error", err)
			s.set(State[T]{Status: StatusOffline, Items: s.State().Items})
			wait = retryInterval
		}
		s.saveAgain()
		s.pause(ctx, wait)
	}
}

func (s *Service[T]) fetch(ctx context.Context) (items T, err error) {
	err = s.Do(ctx, func(ctx context.Context, session []byte) error {
		var err error
		items, err = s.provider.Fetch(ctx, session, s.keep)
		return err
	})
	return items, err
}

// signIn waits for the user to want it, then until they have confirmed a code
// or left. Codes expire: a new one replaces the old one on screen.
func (s *Service[T]) signIn(ctx context.Context) {
	s.mu.Lock()
	wanted := s.wanted
	var attempt context.Context
	if wanted {
		attempt, s.leave = context.WithCancel(ctx)
		defer s.leave()
	}
	s.mu.Unlock()
	if !wanted {
		s.set(State[T]{Status: StatusSignedOut})
		s.pause(ctx, 0)
		return
	}

	s.set(State[T]{Status: StatusLoading})
	for attempt.Err() == nil {
		code, err := s.provider.RequestCode(attempt)
		if err == nil {
			s.set(State[T]{Status: StatusCode, Code: code.User, URL: code.URL})
			if s.poll(attempt, code) {
				s.set(State[T]{Status: StatusLoading})
				return
			}
			continue
		}
		if attempt.Err() != nil {
			return
		}
		s.log.Warn("cannot start signing in", "error", err)
		status := StatusOffline
		if errors.Is(err, ErrRefused) {
			status = StatusRefused
		}
		s.set(State[T]{Status: status})
		sleep(attempt, retryInterval)
	}
}

// poll returns true once signed in, and false when another code is needed.
func (s *Service[T]) poll(ctx context.Context, code Code) bool {
	interval := max(code.Interval, minPollInterval)
	deadline := time.Now().Add(code.Expires)
	for sleep(ctx, interval) && time.Now().Before(deadline) {
		session, err := s.provider.Redeem(ctx, code)
		switch {
		case err == nil:
			s.keep(session)
			s.log.Info("signed in")
			return true
		case errors.Is(err, ErrSlowDown):
			interval += 5 * time.Second
		case errors.Is(err, ErrCodeExpired):
			return false
		case !errors.Is(err, ErrPending) && ctx.Err() == nil:
			s.log.Warn("cannot ask about the code", "error", err)
		}
	}
	return false
}

func (s *Service[T]) signOutAsked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signOut
}

// revoke forgets the session even if the service cannot be told.
func (s *Service[T]) revoke(ctx context.Context) {
	s.lock() // a renewal in progress ends first: its result is what to revoke
	session := s.session
	s.forget()
	s.unlock()
	if session != nil {
		ctx, cancel := context.WithTimeout(ctx, revokeTimeout)
		defer cancel()
		if err := s.provider.Revoke(ctx, session); err != nil {
			s.log.Warn("the service was not told about signing out", "error", err)
		}
	}
	s.mu.Lock()
	s.signOut = false
	s.account, s.endAccount = context.WithCancel(context.Background()) //nolint:gosec // SignOut ends it
	s.mu.Unlock()
	s.log.Info("signed out")
}

func (s *Service[T]) erase() {
	if err := s.store.Delete(); err != nil {
		s.log.Error("cannot delete the session", "error", err)
	}
}

func (s *Service[T]) set(state State[T]) {
	s.mu.Lock()
	same := s.signOut || reflect.DeepEqual(s.state, state)
	if !same {
		s.state = state
	}
	s.mu.Unlock()
	if !same {
		s.changed()
	}
}

// pause waits for Refresh or for a delay, 0 meaning none.
func (s *Service[T]) pause(ctx context.Context, delay time.Duration) {
	var timer <-chan time.Time
	if delay > 0 {
		timer = time.After(delay)
	}
	select {
	case <-ctx.Done():
	case <-s.wake:
	case <-timer:
	}
}

// sleep returns false when ctx ends first.
func sleep(ctx context.Context, delay time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(delay):
		return true
	}
}
