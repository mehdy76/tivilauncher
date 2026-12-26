package jellyfin

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"tivilauncher/internal/source"
)

const (
	refreshInterval = 5 * time.Minute
	codeLifetime    = 9 * time.Minute // the server forgets it after 10
	codeInterval    = 3 * time.Second

	reachTimeout  = 6 * time.Second
	playerTimeout = 25 * time.Second
	playerPoll    = 500 * time.Millisecond
)

// Service follows one account of one server.
type Service struct {
	*source.Service[Items]
	provider *provider // nil without a server
}

// New returns a service; see source.New. server is empty when not configured,
// and device is the name of this PC, as Jellyfin's application gives it.
func New(server, device string, store source.Store, log *slog.Logger, changed func()) *Service {
	if server == "" {
		return &Service{Service: source.New[Items](nil, store, refreshInterval, log, changed)}
	}
	p := &provider{client: newClient(server, device)}
	return &Service{source.New(p, store, refreshInterval, log, changed), p}
}

// Reachable reports whether a Jellyfin server answers at an address.
func Reachable(ctx context.Context, server string) bool {
	ctx, cancel := context.WithTimeout(ctx, reachTimeout)
	defer cancel()
	return newClient(server, "").isServer(ctx)
}

// Find returns a known item.
func (s *Service) Find(id string) (Item, bool) {
	items := s.State().Items
	for _, row := range [][]Item{items.Resume, items.Latest} {
		for _, item := range row {
			if item.ID == id {
				return item, true
			}
		}
	}
	return Item{}, false
}

// Play starts an item in Jellyfin's application, which may still be starting.
func (s *Service) Play(ctx context.Context, item Item) error {
	if s.provider == nil {
		return errors.New("no server")
	}
	ctx, cancel := context.WithTimeout(ctx, playerTimeout)
	defer cancel()
	for {
		session := s.provider.current()
		player, err := s.provider.client.player(ctx, session)
		if err == nil {
			id, position := item.ID, item.resume
			if item.series {
				// Playing a whole series would start with its very first episode.
				if id, position, err = s.provider.client.nextUp(ctx, session, item.ID); err != nil {
					return err
				}
			}
			return s.provider.client.play(ctx, session, player, id, position)
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(playerPoll):
		}
	}
}

type provider struct {
	client   *client
	deviceID string // of the sign-in in progress

	mu   sync.Mutex
	last session
}

func (p *provider) current() session {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}

func (p *provider) RequestCode(ctx context.Context) (source.Code, error) {
	p.deviceID = rand.Text()
	q, err := p.client.initiate(ctx, p.deviceID)
	if hasStatus(err, http.StatusUnauthorized) {
		err = fmt.Errorf("%w: Quick Connect is disabled on the server", source.ErrRefused)
	}
	return source.Code{
		User: q.Code, URL: p.client.base + "/web/#/quickconnect", Secret: q.Secret,
		Expires: codeLifetime, Interval: codeInterval,
	}, err
}

func (p *provider) Redeem(ctx context.Context, code source.Code) ([]byte, error) {
	confirmed, err := p.client.confirmed(ctx, p.deviceID, code.Secret)
	if hasStatus(err, http.StatusNotFound) {
		return nil, source.ErrCodeExpired
	}
	if err != nil {
		return nil, err
	}
	if !confirmed {
		return nil, source.ErrPending
	}
	s, err := p.client.authenticate(ctx, p.deviceID, code.Secret)
	if err != nil {
		return nil, err
	}
	s.Server = p.client.base
	return json.Marshal(s)
}

func (p *provider) Fetch(ctx context.Context, data []byte, renewed func([]byte)) (Items, error) {
	var s session
	if err := json.Unmarshal(data, &s); err != nil {
		return Items{}, fmt.Errorf("%w: unreadable session", source.ErrSessionOver)
	}
	legacy := s.Server == "" // saved before the server was
	if legacy {
		s.Server = p.client.base
	}
	if s.Server != p.client.base {
		return Items{}, fmt.Errorf("%w: another server is configured", source.ErrSessionOver)
	}
	p.mu.Lock()
	p.last = s
	p.mu.Unlock()
	resume, err := p.client.resume(ctx, s)
	var latest []Item
	if err == nil {
		latest, err = p.client.latest(ctx, s)
	}
	if hasStatus(err, http.StatusUnauthorized) && p.client.isServer(ctx) {
		return Items{}, fmt.Errorf("%w: %w", source.ErrSessionOver, err)
	}
	if err == nil && legacy {
		if data, err := json.Marshal(s); err == nil {
			renewed(data)
		}
	}
	return Items{Resume: resume, Latest: latest}, err
}

func (p *provider) Revoke(ctx context.Context, data []byte) error {
	var s session
	if err := json.Unmarshal(data, &s); err != nil {
		return errors.New("unreadable session")
	}
	p.mu.Lock()
	p.last = session{}
	p.mu.Unlock()
	if s.Server != "" && s.Server != p.client.base {
		return nil
	}
	return p.client.logout(ctx, s)
}
