package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/source"
)

const (
	refreshInterval = 15 * time.Minute
	// dailyBudget is what may be spent of the 10,000 units that Google gives each
	// day. The rest is for starting the launcher again.
	dailyBudget = 7000
	quotaRest   = time.Hour
)

// ClientFile holds the Credentials, encrypted. The configuration window writes it.
const ClientFile = "youtube.client"

// Credentials identify an application registered by the user on Google Cloud, of
// type "TVs and Limited Input devices". Its secret must never be logged.
type Credentials struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

// The application of the project, set by build.ps1. Anybody can read them in the
// programs: Google does not count on the secret of an installed application.
var (
	BuiltInClientID     = ""
	BuiltInClientSecret = ""
)

// BuiltIn is what serves those who have not registered their own application. It
// is not valid when this version has none.
func BuiltIn() Credentials { return Credentials{BuiltInClientID, BuiltInClientSecret} }

var (
	clientID     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}\.apps\.googleusercontent\.com$`)
	clientSecret = regexp.MustCompile(`^[!-~]{8,128}$`)
)

// Valid reports whether they look like what Google gives.
func (c Credentials) Valid() bool {
	return clientID.MatchString(c.ClientID) && clientSecret.MatchString(c.ClientSecret)
}

// LoadCredentials returns empty ones when there are none.
func LoadCredentials(store source.Store) (Credentials, error) {
	data, err := store.Load()
	if err != nil || data == nil {
		return Credentials{}, err
	}
	var c Credentials
	if err := json.Unmarshal(data, &c); err != nil || !c.Valid() {
		return Credentials{}, errors.New("unreadable identifier")
	}
	return c, nil
}

// Save keeps them.
func (c Credentials) Save(store source.Store) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return store.Save(data)
}

const (
	channelTime    = 15 * time.Minute // before asking again for the same channel
	channelTimeout = 20 * time.Second
	maxChannelsAt  = 32 // kept at once
)

// Service follows the subscriptions of one account.
type Service struct {
	*source.Service[Items]
	client *client // nil without credentials

	mu       sync.Mutex
	channels map[string]channelVideos // those opened lately
}

type channelVideos struct {
	videos  []Video
	expires time.Time
}

// New returns a service; see source.New. Without credentials, it uses those built
// in, and is not configured if there are none.
func New(c Credentials, store source.Store, log *slog.Logger, changed func()) *Service {
	if !c.Valid() {
		c = BuiltIn()
	}
	if !c.Valid() {
		return &Service{Service: source.New[Items](nil, store, refreshInterval, log, changed)}
	}
	return newService(&provider{client: newClient(c)}, store, log, changed)
}

func newService(p *provider, store source.Store, log *slog.Logger, changed func()) *Service {
	return &Service{Service: source.New(p, store, refreshInterval, log, changed), client: p.client}
}

// Channel returns the latest videos of a channel that the user is subscribed to.
func (s *Service) Channel(ctx context.Context, id string) ([]Video, error) {
	if !slices.ContainsFunc(s.State().Items.Channels, func(c Channel) bool { return c.ID == id }) {
		return nil, errors.New("not a subscription")
	}
	s.mu.Lock()
	known, ok := s.channels[id]
	s.mu.Unlock()
	if ok && time.Now().Before(known.expires) {
		return known.videos, nil
	}
	ctx, cancel := context.WithTimeout(ctx, channelTimeout)
	defer cancel()
	var videos []Video
	err := s.Do(ctx, func(ctx context.Context, data []byte) error {
		var held session
		if err := json.Unmarshal(data, &held); err != nil {
			return err
		}
		var err error
		videos, err = s.client.channel(ctx, held, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.channels == nil || len(s.channels) >= maxChannelsAt {
		s.channels = map[string]channelVideos{}
	}
	s.channels[id] = channelVideos{videos, time.Now().Add(channelTime)}
	return videos, nil
}

// Find returns a known video.
func (s *Service) Find(id string) (Video, bool) {
	items := s.State().Items
	for _, row := range [][]Video{items.Recent, items.Earlier} {
		for _, video := range row {
			if video.ID == id {
				return video, true
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, channel := range s.channels {
		for _, video := range channel.videos {
			if video.ID == id {
				return video, true
			}
		}
	}
	return Video{}, false
}

// Address is where a video is.
func (v Video) Address() string { return "https://www.youtube.com/watch?v=" + v.ID }

// provider is never used concurrently, except for Renew, which only reads client.
type provider struct {
	client *client

	// What Fetch gave last, given again until the quota allows to ask.
	items Items
	err   error
	next  time.Time
}

func (p *provider) RequestCode(ctx context.Context) (source.Code, error) {
	p.forget()
	code, err := p.client.deviceCode(ctx)
	if err == nil {
		// Google only checks the secret here. Better now than once the user has
		// taken their phone.
		_, err = p.client.tokenFor(ctx, code.Device)
		if !errors.Is(err, errClient) {
			err = nil
		}
	}
	if errors.Is(err, errClient) {
		err = fmt.Errorf("%w: %w", source.ErrRefused, err)
	}
	return source.Code{
		User: code.User, URL: code.URL, Secret: code.Device,
		Expires: time.Duration(code.Expires) * time.Second, Interval: time.Duration(code.Interval) * time.Second,
	}, err
}

func (p *provider) Redeem(ctx context.Context, code source.Code) ([]byte, error) {
	s, err := p.client.tokenFor(ctx, code.Secret)
	switch {
	case errors.Is(err, errSlowDown):
		return nil, source.ErrSlowDown
	case errors.Is(err, errGrant), errors.Is(err, errDenied):
		return nil, source.ErrCodeExpired
	case err != nil:
		return nil, err
	}
	return json.Marshal(s)
}

func (p *provider) Fetch(ctx context.Context, data []byte, _ func([]byte)) (Items, error) {
	s, err := p.read(data)
	if err != nil {
		return Items{}, err
	}
	now := time.Now()
	if now.Before(p.next) {
		return p.items, p.err
	}
	items, cost, err := p.client.latest(ctx, s, now)
	if errors.Is(err, source.ErrExpired) || ctx.Err() != nil {
		return Items{}, err // to do again at once
	}
	rest := time.Duration(cost) * 24 * time.Hour / dailyBudget
	if errors.Is(err, errQuota) {
		rest = max(rest, quotaRest)
	}
	p.items, p.err, p.next = items, err, now.Add(rest)
	return items, err
}

// Renew only ends the session when Google refuses it: anything else may be
// temporary.
func (p *provider) Renew(ctx context.Context, data []byte) ([]byte, error) {
	s, err := p.read(data)
	if err != nil {
		return nil, err
	}
	s, err = p.client.refresh(ctx, s)
	if errors.Is(err, errGrant) || errors.Is(err, errClient) {
		return nil, fmt.Errorf("%w: %w", source.ErrSessionOver, err)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(s)
}

func (p *provider) Revoke(ctx context.Context, data []byte) error {
	p.forget()
	var s session
	if err := json.Unmarshal(data, &s); err != nil {
		return errors.New("unreadable session")
	}
	return p.client.revoke(ctx, s)
}

func (p *provider) read(data []byte) (session, error) {
	var s session
	if err := json.Unmarshal(data, &s); err != nil {
		return s, fmt.Errorf("%w: unreadable session", source.ErrSessionOver)
	}
	if s.ClientID != p.client.credentials.ClientID {
		return s, fmt.Errorf("%w: another identifier is configured", source.ErrSessionOver)
	}
	return s, nil
}

// forget is for another account not to see the videos of this one.
func (p *provider) forget() { p.items, p.err, p.next = Items{}, nil, time.Time{} }
