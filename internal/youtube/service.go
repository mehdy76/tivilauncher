package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"tivilauncher/internal/plain"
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

	searchTime    = time.Hour // before spending another one on the same text
	searchTimeout = 20 * time.Second
	maxSearchesAt = 32  // kept at once
	maxSearch     = 200 // characters
)

var errNoText = errors.New("nothing to search for")

// Service follows the subscriptions of one account.
type Service struct {
	*source.Service[Items]
	client   *client   // nil without credentials
	provider *provider // as well

	mu       sync.Mutex
	channels map[string]remembered // those opened lately
	searches map[string]remembered // by plain words
}

type remembered struct {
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
	return newService(&provider{client: newClient(c), log: log}, store, log, changed)
}

func newService(p *provider, store source.Store, log *slog.Logger, changed func()) *Service {
	return &Service{Service: source.New(p, store, refreshInterval, log, changed), client: p.client, provider: p}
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
		s.channels = map[string]remembered{}
	}
	s.channels[id] = remembered{videos, time.Now().Add(channelTime)}
	return videos, nil
}

// Followed returns what the subscriptions have for a text, without spending a
// search: the latest videos of the channel of that name, or else of one that
// sounds like it, or else the known videos whose title and channel have all its
// words.
func (s *Service) Followed(ctx context.Context, text string) ([]Video, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errNoText
	}
	// Only to know whether there is an account.
	if err := s.Do(ctx, func(context.Context, []byte) error { return nil }); err != nil {
		return nil, err
	}
	wanted := plain.Words(text)
	if len(wanted) == 0 {
		return nil, nil
	}
	items := s.State().Items
	// Without spaces, because a name heard may be cut anywhere.
	name := strings.Join(wanted, "")
	for _, channel := range items.Channels {
		if strings.Join(plain.Words(channel.Name), "") == name {
			return s.Channel(ctx, channel.ID)
		}
	}
	// After all the names, for an exact one to win.
	if sound := plain.Sounds(text); telling(sound) {
		for _, channel := range items.Channels {
			if plain.Sounds(channel.Name) == sound {
				return s.Channel(ctx, channel.ID)
			}
		}
	}

	known := slices.Concat(items.Recent, items.Earlier)
	s.mu.Lock()
	for _, channel := range items.Channels { // not those of a previous account
		known = append(known, s.channels[channel.ID].videos...)
	}
	s.mu.Unlock()
	var videos []Video
	seen := map[string]bool{}
	for _, video := range known {
		if seen[video.ID] {
			continue
		}
		seen[video.ID] = true
		words := plain.Words(video.Title + " " + video.Channel)
		if !slices.ContainsFunc(wanted, func(w string) bool { return !slices.Contains(words, w) }) {
			videos = append(videos, video)
		}
	}
	return videos, nil
}

const (
	maxNamed = 3 // channels given for one sentence
	maxRun   = 4 // words that a name may be heard as
)

// telling reports whether a sound is long enough not to be that of any word.
func telling(sound string) bool { return utf8.RuneCountInString(sound) >= 4 }

// Named returns the names of the subscribed channels that a sentence seems to
// mention, those written exactly first.
func (s *Service) Named(text string) []string {
	words := plain.Words(text)
	written, heard := map[string]bool{}, map[string]bool{}
	for i := range words {
		for j := i + 1; j <= min(i+maxRun, len(words)); j++ {
			if run := strings.Join(words[i:j], ""); len(run) > 2 { // a channel may be called "Le"
				written[run] = true
			}
			if sound := plain.Sounds(strings.Join(words[i:j], " ")); telling(sound) {
				heard[sound] = true
			}
		}
	}
	var exact, alike []string
	for _, channel := range s.State().Items.Channels {
		switch {
		case written[strings.Join(plain.Words(channel.Name), "")]:
			exact = append(exact, channel.Name)
		case heard[plain.Sounds(channel.Name)]:
			alike = append(alike, channel.Name)
		}
	}
	names := append(exact, alike...)
	return names[:min(len(names), maxNamed)]
}

// Search looks into all of YouTube, the most relevant video first. Google allows
// few searches a day: see what Followed gives before.
func (s *Service) Search(ctx context.Context, text string) ([]Video, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errNoText
	}
	if utf8.RuneCountInString(text) > maxSearch {
		return nil, errors.New("too long to search for")
	}
	key := strings.Join(plain.Words(text), " ")
	if key == "" { // only symbols
		key = text
	}
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()
	var videos []Video
	err := s.Do(ctx, func(ctx context.Context, data []byte) error {
		s.mu.Lock()
		known, ok := s.searches[key]
		s.mu.Unlock()
		if ok && time.Now().Before(known.expires) {
			videos = known.videos
			return nil
		}
		var held session
		if err := json.Unmarshal(data, &held); err != nil {
			return err
		}
		var err error
		if videos, err = s.client.search(ctx, held, text); err != nil {
			return err
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.searches == nil || len(s.searches) >= maxSearchesAt {
			s.searches = map[string]remembered{}
		}
		s.searches[key] = remembered{videos, time.Now().Add(searchTime)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return videos, nil
}

// Find returns a known video, even one found by a search that has expired since:
// it may still be on screen.
func (s *Service) Find(id string) (Video, bool) {
	items := s.State().Items
	for _, row := range [][]Video{items.Recent, items.Earlier, items.Suggested} {
		for _, video := range row {
			if video.ID == id {
				return video, true
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, all := range []map[string]remembered{s.channels, s.searches} {
		for _, known := range all {
			for _, video := range known.videos {
				if video.ID == id {
					return video, true
				}
			}
		}
	}
	return Video{}, false
}

// Address is where a video is.
func (v Video) Address() string { return "https://www.youtube.com/watch?v=" + v.ID }

// provider is never used concurrently, except for Renew, which only reads client,
// and for its history.
type provider struct {
	client  *client
	log     *slog.Logger
	region  string
	history history

	popular      []Video
	popularUntil time.Time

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
	// Without the clock that stops while the PC sleeps: what was fetched before the
	// night is old.
	now := time.Now().Round(0)
	if now.Before(p.next) {
		return p.items, p.err
	}
	items, cost, err := p.latest(ctx, s, now)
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
func (p *provider) forget() {
	p.items, p.err, p.next = Items{}, nil, time.Time{}
	p.popular, p.popularUntil = nil, time.Time{} // chosen by its categories
}
