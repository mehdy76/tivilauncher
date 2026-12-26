package source

import (
	"bytes"
	"context"
	"errors"
)

// Do runs f with the session, to ask the service for something besides what Run
// fetches. When f returns ErrExpired, the session is renewed and f runs once
// more. Calls may overlap each other and Run: one of them renews the session, the
// others wait for the result. Signing out ends the context of f. The session
// must neither be kept after f nor be logged.
func (s *Service[T]) Do(ctx context.Context, f func(ctx context.Context, session []byte) error) error {
	inner, cancel := s.whileSignedIn(ctx)
	defer cancel()
	err := s.do(inner, f)
	if err != nil && ctx.Err() == nil && inner.Err() != nil {
		return ErrSignedOut
	}
	return err
}

func (s *Service[T]) do(ctx context.Context, f func(context.Context, []byte) error) error {
	if err := s.waitTurn(ctx); err != nil {
		return err
	}
	session := s.session
	s.unlock()
	if session == nil {
		return ErrSignedOut
	}
	err := f(ctx, session)
	renewer, ok := s.provider.(Renewer)
	if !ok || !errors.Is(err, ErrExpired) {
		return err
	}
	if session, err = s.renew(ctx, renewer, session); err != nil {
		return err
	}
	return f(ctx, session)
}

// renew returns the session that replaces an expired one. It is saved before
// anybody uses it: the expired one is worth nothing any more.
func (s *Service[T]) renew(ctx context.Context, renewer Renewer, expired []byte) ([]byte, error) {
	if err := s.waitTurn(ctx); err != nil {
		return nil, err
	}
	defer s.unlock()
	if s.session == nil {
		return nil, ErrSignedOut
	}
	if !bytes.Equal(s.session, expired) {
		return s.session, nil // somebody else did it meanwhile
	}
	session, err := renewer.Renew(ctx, expired)
	if err != nil {
		if errors.Is(err, ErrSessionOver) {
			s.Refresh() // Run will find out too, and tell the user
		}
		return nil, err
	}
	s.session = session
	s.save()
	return session, nil
}

// whileSignedIn returns a context that also ends when the user signs out.
func (s *Service[T]) whileSignedIn(ctx context.Context) (context.Context, context.CancelFunc) {
	s.mu.Lock()
	account := s.account
	s.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	if account.Err() != nil {
		cancel()
	}
	stop := context.AfterFunc(account, cancel)
	return ctx, func() { stop(); cancel() }
}

func (s *Service[T]) lock()   { s.turn <- struct{}{} }
func (s *Service[T]) unlock() { <-s.turn }

func (s *Service[T]) waitTurn(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	select {
	case s.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service[T]) load() {
	s.lock()
	defer s.unlock()
	var err error
	if s.session, err = s.store.Load(); err != nil {
		s.log.Error("cannot read the session, signing in again", "error", err)
	}
}

// close waits for a renewal in progress, whose result would be lost if the
// program ended, and lets no other start.
func (s *Service[T]) close() {
	s.lock()
	defer s.unlock()
	if s.signOutAsked() {
		s.forget() // a renewed session may have been saved since
	} else if s.unsaved {
		s.save()
	}
	s.session = nil
}

func (s *Service[T]) hasSession() bool {
	s.lock()
	defer s.unlock()
	return s.session != nil
}

func (s *Service[T]) keep(session []byte) {
	s.lock()
	defer s.unlock()
	s.session = session
	s.save()
}

func (s *Service[T]) saveAgain() {
	s.lock()
	defer s.unlock()
	if s.unsaved {
		s.save()
	}
}

// save needs the turn, as forget does.
func (s *Service[T]) save() {
	err := s.store.Save(s.session)
	s.unsaved = err != nil
	if err != nil {
		s.log.Error("cannot save the session, trying again soon", "error", err)
	}
}

func (s *Service[T]) forget() {
	s.session, s.unsaved = nil, false
	s.erase()
}
