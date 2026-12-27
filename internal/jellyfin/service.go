package jellyfin

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"tivilauncher/internal/source"
)

const (
	refreshInterval = 5 * time.Minute
	codeLifetime    = 9 * time.Minute // the server forgets it after 10
	codeInterval    = 3 * time.Second

	reachTimeout  = 6 * time.Second
	playerTimeout = 25 * time.Second
	playerPoll    = 500 * time.Millisecond

	searchTimeout = 10 * time.Second
	maxSearch     = 200 // characters
	maxFound      = 200 // items remembered from searches
)

// Service follows one account of one server.
type Service struct {
	*source.Service[Items]
	provider *provider // nil without a server

	mu    sync.Mutex
	found map[string]Item // by searches, so that they can be played
}

// New returns a service; see source.New. server is empty when not configured,
// and device is the name of this PC, as Jellyfin's application gives it.
func New(server, device string, store source.Store, log *slog.Logger, changed func()) *Service {
	if server == "" {
		return &Service{Service: source.New[Items](nil, store, refreshInterval, log, changed)}
	}
	p := &provider{client: newClient(server, device)}
	return &Service{Service: source.New(p, store, refreshInterval, log, changed), provider: p}
}

// Reachable reports whether a Jellyfin server answers at an address.
func Reachable(ctx context.Context, server string) bool {
	ctx, cancel := context.WithTimeout(ctx, reachTimeout)
	defer cancel()
	return newClient(server, "").isServer(ctx)
}

// Find returns a known item: one of the rows, or one that a search returned.
func (s *Service) Find(id string) (Item, bool) {
	items := s.State().Items
	for _, row := range [][]Item{items.Resume, items.Latest, items.Suggested} {
		for _, item := range row {
			if item.ID == id {
				return item, true
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.found[id]
	return item, ok
}

// Search returns the films and series matching a text, the best first.
func (s *Service) Search(ctx context.Context, text string) ([]Item, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxSearch {
		return nil, errors.New("nothing to search, or too much")
	}
	if s.provider == nil {
		return nil, source.ErrSignedOut
	}
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()
	var items []Item
	err := s.Do(ctx, func(ctx context.Context, _ []byte) error {
		// Not the stored session: only Fetch checks which server it belongs to.
		session := s.provider.current()
		if session.Token == "" {
			return source.ErrSignedOut
		}
		var err error
		items, err = s.provider.client.search(ctx, session, text)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.remember(items)
	return items, nil
}

func (s *Service) remember(items []Item) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.found == nil || len(s.found)+len(items) > maxFound {
		s.found = make(map[string]Item)
	}
	for _, item := range items {
		s.found[item.ID] = item
	}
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
			if item.Series {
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

	ideas ideas // only used by Fetch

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
	// At the same time as the rest, to wait only once for a slow server.
	suggested := make(chan []Item, 1)
	go func() { suggested <- p.suggested(ctx, s) }()
	resume, err := p.client.resume(ctx, s)
	var latest []Item
	if err == nil {
		latest, err = p.client.latest(ctx, s)
	}
	advised := <-suggested
	if hasStatus(err, http.StatusUnauthorized) && p.client.isServer(ctx) {
		return Items{}, fmt.Errorf("%w: %w", source.ErrSessionOver, err)
	}
	if err == nil && legacy {
		if data, err := json.Marshal(s); err == nil {
			renewed(data)
		}
	}
	return Items{Resume: resume, Latest: latest, Suggested: without(advised, resume)}, err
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
