package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/source"
)

const (
	refreshInterval  = time.Minute
	validateInterval = time.Hour // required by Twitch
)

// BuiltInClientID identifies the Twitch application of the project. It is set by
// build.ps1, and empty in a build made without it. Twitch does not treat it as a
// secret: anybody can read it in the program.
var BuiltInClientID = ""

// Service follows the live channels of one account, and browses the others on
// demand. Its methods are safe for concurrent use. Those that ask Twitch return
// source.ErrSignedOut without an account, source.ErrSessionOver when the user
// has to sign in again, or a RateLimitError.
type Service struct {
	*source.Service[[]Stream]
	provider *provider // nil without a client identifier
	cache    cache
}

// New returns a service; see source.New.
func New(clientID string, store source.Store, log *slog.Logger, changed func()) *Service {
	if clientID == "" {
		return &Service{Service: source.New[[]Stream](nil, store, refreshInterval, log, changed)}
	}
	return newService(&provider{client: newClient(clientID)}, store, log, changed)
}

func newService(p *provider, store source.Store, log *slog.Logger, changed func()) *Service {
	return &Service{Service: source.New(p, store, refreshInterval, log, changed), provider: p}
}

// Account is who is signed in.
type Account struct {
	ID    string `json:"id"`
	Login string `json:"login"`
	// CanChat is false for a session made before TiviLauncher could write in
	// the chat: everything else works, but this takes signing in again.
	CanChat bool `json:"canChat"`
}

// Account returns who is signed in, or false when nobody is or it is not known
// yet. It is known, and changes, no later than State.
func (s *Service) Account() (Account, bool) {
	if s.provider == nil {
		return Account{}, false
	}
	if status := s.State().Status; status != source.StatusReady && status != source.StatusOffline {
		return Account{}, false
	}
	u := s.provider.lastUser()
	return Account{ID: u.ID, Login: u.Login, CanChat: u.canChat()}, u.ID != ""
}

// ask runs f with a valid token and its owner, a second time if the token had
// expired.
func (s *Service) ask(ctx context.Context, f func(context.Context, Token, user) error) error {
	return s.Do(ctx, func(ctx context.Context, session []byte) error {
		token, err := decode(session)
		if err != nil {
			return err
		}
		u, err := s.provider.identify(ctx, token)
		if err != nil {
			return err
		}
		return f(ctx, token, u)
	})
}

type provider struct {
	client *client

	mu        sync.Mutex
	validated string // access token that was checked
	checkedAt time.Time
	user      user
}

func (p *provider) RequestCode(ctx context.Context) (source.Code, error) {
	code, err := p.client.deviceCode(ctx)
	if errors.Is(err, errRejected) {
		err = fmt.Errorf("%w: %w", source.ErrRefused, err)
	}
	return source.Code{
		User: code.User, URL: code.URL, Secret: code.Device,
		Expires: time.Duration(code.Expires) * time.Second, Interval: time.Duration(code.Interval) * time.Second,
	}, err
}

func (p *provider) Redeem(ctx context.Context, code source.Code) ([]byte, error) {
	token, err := p.client.tokenFor(ctx, code.Secret)
	switch {
	case errors.Is(err, errPending):
		return nil, source.ErrPending
	case errors.Is(err, errSlowDown):
		return nil, source.ErrSlowDown
	case errors.Is(err, errRejected):
		return nil, source.ErrCodeExpired
	case err != nil:
		return nil, err
	}
	p.mu.Lock()
	p.user, p.validated = user{}, "" // may be somebody else
	p.mu.Unlock()
	return json.Marshal(token)
}

func decode(session []byte) (Token, error) {
	var token Token
	if err := json.Unmarshal(session, &token); err != nil {
		return Token{}, fmt.Errorf("%w: unreadable session", source.ErrSessionOver)
	}
	return token, nil
}

// Fetch reports errExpired when Renew is needed.
func (p *provider) Fetch(ctx context.Context, session []byte, _ func([]byte)) ([]Stream, error) {
	token, err := decode(session)
	if err != nil {
		return nil, err
	}
	user, err := p.identify(ctx, token)
	if err != nil {
		return nil, err
	}
	return p.client.followedStreams(ctx, token, user.ID)
}

// Renew trades an expired token. Only a refusal ends the session: anything else
// may be temporary.
func (p *provider) Renew(ctx context.Context, session []byte) ([]byte, error) {
	token, err := decode(session)
	if err != nil {
		return nil, err
	}
	// The old token is lost once Twitch has answered: do not give up half-way.
	token, err = p.client.refresh(context.WithoutCancel(ctx), token)
	if errors.Is(err, errRejected) {
		return nil, fmt.Errorf("%w: %w", source.ErrSessionOver, err)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(token)
}

// identify returns the owner of a token, checked every hour.
func (p *provider) identify(ctx context.Context, token Token) (user, error) {
	p.mu.Lock()
	known, u := p.validated == token.Access && p.client.now().Sub(p.checkedAt) < validateInterval, p.user
	p.mu.Unlock()
	if known {
		return u, nil
	}
	u, err := p.client.validate(ctx, token)
	if err != nil {
		return user{}, err
	}
	p.mu.Lock()
	p.user, p.validated, p.checkedAt = u, token.Access, p.client.now()
	p.mu.Unlock()
	return u, nil
}

func (p *provider) lastUser() user {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.user
}

func (u user) canChat() bool { return slices.Contains(u.Scopes, chatScope) }

func (p *provider) Revoke(ctx context.Context, session []byte) error {
	token, err := decode(session)
	if err != nil {
		return errors.New("unreadable session")
	}
	return p.client.revoke(ctx, token)
}
