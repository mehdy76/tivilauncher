package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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

// Service follows the live channels of one account.
type Service = source.Service[[]Stream]

// New returns a service; see source.New.
func New(clientID string, store source.Store, log *slog.Logger, changed func()) *Service {
	if clientID == "" {
		return source.New[[]Stream](nil, store, refreshInterval, log, changed)
	}
	return source.New(&provider{client: newClient(clientID)}, store, refreshInterval, log, changed)
}

type provider struct {
	client    *client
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
	return json.Marshal(token)
}

// Fetch renews the token when it has expired. Only a refused renewal ends the
// session: anything else may be temporary.
func (p *provider) Fetch(ctx context.Context, session []byte, renewed func([]byte)) ([]Stream, error) {
	var token Token
	if err := json.Unmarshal(session, &token); err != nil {
		return nil, fmt.Errorf("%w: unreadable session", source.ErrSessionOver)
	}
	streams, err := p.streams(ctx, token)
	if !errors.Is(err, errExpired) {
		return streams, err
	}
	// The old token is lost once Twitch has answered: do not give up half-way.
	token, err = p.client.refresh(context.WithoutCancel(ctx), token)
	if errors.Is(err, errRejected) {
		return nil, fmt.Errorf("%w: %w", source.ErrSessionOver, err)
	}
	if err != nil {
		return nil, err
	}
	if session, err = json.Marshal(token); err != nil {
		return nil, err
	}
	renewed(session)
	return p.streams(ctx, token)
}

func (p *provider) streams(ctx context.Context, token Token) ([]Stream, error) {
	if p.validated != token.Access || p.client.now().Sub(p.checkedAt) >= validateInterval {
		user, err := p.client.validate(ctx, token)
		if err != nil {
			return nil, err
		}
		p.user, p.validated, p.checkedAt = user, token.Access, p.client.now()
	}
	return p.client.followedStreams(ctx, token, p.user.ID)
}

func (p *provider) Revoke(ctx context.Context, session []byte) error {
	var token Token
	if err := json.Unmarshal(session, &token); err != nil {
		return errors.New("unreadable session")
	}
	return p.client.revoke(ctx, token)
}
