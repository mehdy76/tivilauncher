package seerr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"tivilauncher/internal/module"
)

const (
	firstRetry = time.Minute // doubled up to lastRetry
	lastRetry  = 15 * time.Minute
	atOnce     = 4   // titles asked for together
	maxNames   = 500 // titles remembered
)

// Statuses of the server.
const (
	statusUnconfigured = "unconfigured"
	statusConnecting   = "connecting"
	statusReady        = "ready"
	statusRefused      = "refused" // the key
	statusOffline      = "offline"
)

// Why a server is not kept.
const (
	badAddress = "address"
	badServer  = "notseerr"
	badKey     = "key"
	noAnswer   = "offline"
)

// State is what the page always knows. The key is not in it.
type State struct {
	Address string `json:"address"`
	Status  string `json:"status"`
	Ideas   Ideas  `json:"ideas"`
}

// session is the secret that is kept. It must never be logged.
type session struct {
	Key    string `json:"key"`
	Server string `json:"server"` // the only one that may receive the key
}

type nameKey struct {
	kind     string
	id       int
	language string
}

// Service talks to the server that the user chose.
type Service struct {
	host      module.Host
	transport http.RoundTripper // nil for the network

	keeping sync.Mutex // held while the server and its key change together

	mu     sync.Mutex
	turn   int     // grows with every connect and forget: the last one wins
	client *client // nil without a server and its key
	status string
	names  map[nameKey]Title // requests only have a number

	ideas    Ideas
	dueAt    time.Time     // when to read them again
	patience time.Duration // after a failure
	spoken   string        // their language
	gone     []requested   // since the last reading began

	wake chan struct{} // a server was just chosen
}

func newService(host module.Host, transport http.RoundTripper) *Service {
	s := &Service{host: host, transport: transport, status: statusUnconfigured, names: make(map[nameKey]Title), wake: make(chan struct{}, 1)}
	kept, err := s.kept()
	if err != nil {
		host.Log.Error("the key of Seerr cannot be read", "error", err)
	}
	if address := s.address(); address != "" {
		s.status = statusRefused // until there is a key
		if kept.Key != "" && kept.Server == address {
			s.client, s.status = newClient(address, kept.Key, transport), statusConnecting
		}
	}
	return s
}

func (s *Service) address() string {
	if settings, ok := s.host.Settings().(*Settings); ok {
		return settings.URL
	}
	return ""
}

func (s *Service) kept() (kept session, err error) {
	data, err := s.host.Secret.Load()
	if err != nil || data == nil {
		return session{}, err
	}
	return kept, json.Unmarshal(data, &kept)
}

// State implements module.Service.
func (s *Service) State() any {
	address := s.address() // takes a lock of the launcher
	s.mu.Lock()
	defer s.mu.Unlock()
	return State{address, s.status, s.ideas}
}

// Run looks for the server until it answers once. The calls then tell how it is.
func (s *Service) Run(ctx context.Context) {
	for wait := firstRetry; ; wait = min(2*wait, lastRetry) {
		c, status := s.current()
		if status == statusReady {
			wait = firstRetry // for the next time it goes away
		}
		if c != nil && (status == statusConnecting || status == statusOffline) {
			s.tell(c, c.check(ctx))
		}
		s.findIdeas(ctx)
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
			wait = firstRetry
		case <-time.After(wait):
		}
	}
}

func (s *Service) current() (*client, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.client, s.status
}

// tell changes the status after reading something, unless c was replaced meanwhile.
func (s *Service) tell(c *client, err error) {
	status := statusReady
	switch {
	case errors.Is(err, context.Canceled):
		return
	case keyRefused(err):
		status = statusRefused
	case unreachable(err):
		status = statusOffline
	}
	if err != nil {
		s.host.Log.Warn("Seerr did not answer well", "error", err)
	}
	s.mu.Lock()
	changed := s.client == c && s.status != status
	if changed {
		s.status = status
	}
	s.mu.Unlock()
	if changed {
		s.host.Changed()
	}
}

var goodKey = regexp.MustCompile(`^[\x21-\x7e]{1,300}$`)

// connect keeps a server and its key once both are proved good. It returns why not.
func (s *Service) connect(ctx context.Context, typed, key string) (string, error) {
	turn := s.next()
	candidates := addresses(typed)
	if len(candidates) == 0 {
		return badAddress, nil
	}
	var base string
	var err error
	for _, candidate := range candidates {
		found, failed := probe(ctx, candidate, s.transport)
		if failed == nil {
			base, err = found, nil
			break
		}
		if !errors.Is(err, errNotSeerr) { // it says more than a silence
			err = failed
		}
	}
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.Is(err, errNotSeerr):
		return badServer, nil
	case err != nil:
		s.host.Log.Warn("no Seerr server there", "error", err)
		return noAnswer, nil
	}
	if key = strings.TrimSpace(key); key == "" {
		if kept, err := s.kept(); err == nil && kept.Server == base {
			key = kept.Key
		}
	}
	if !goodKey.MatchString(key) {
		return badKey, nil
	}
	c := newClient(base, key, s.transport)
	if err := c.check(ctx); keyRefused(err) {
		return badKey, nil
	} else if err != nil {
		s.host.Log.Warn("cannot check the key of Seerr", "error", err)
		return noAnswer, nil
	}
	secret, err := json.Marshal(session{Key: key, Server: base})
	if err != nil {
		return "", err
	}
	s.keeping.Lock()
	defer s.keeping.Unlock()
	if s.overtaken(turn) {
		return "", errOvertaken
	}
	if err := s.host.Secret.Save(secret); err != nil {
		return "", err
	}
	s.use(c, statusReady)
	s.host.Save(&Settings{URL: base})
	return "", nil
}

// errOvertaken is for a server that the user gave up while it was slow to answer.
var errOvertaken = errors.New("seerr: another choice was made meanwhile")

func (s *Service) next() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.turn++
	return s.turn
}

func (s *Service) overtaken(turn int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.turn != turn
}

func (s *Service) forget() error {
	s.next()
	s.keeping.Lock()
	defer s.keeping.Unlock()
	if err := s.host.Secret.Delete(); err != nil {
		return err
	}
	s.use(nil, statusUnconfigured)
	s.host.Save(&Settings{})
	return nil
}

func (s *Service) use(c *client, status string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.client, s.status = c, status
	clear(s.names)
	s.ideas, s.dueAt, s.patience = Ideas{}, time.Time{}, 0
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Call implements module.Service.
func (s *Service) Call(ctx context.Context, method string, argument json.RawMessage) (any, error) {
	var a struct {
		Address, Key, List, Text, Kind string
		Page, ID                       int
		Seasons                        []int
		Quality                        *Quality
	}
	if err := json.Unmarshal(argument, &a); err != nil {
		return nil, errors.New("seerr: unreadable argument") // it may hold the key
	}
	switch method {
	case "connect":
		return s.connect(ctx, a.Address, a.Key)
	case "forget":
		return nil, s.forget()
	}
	c, _ := s.current()
	if c == nil {
		return nil, errors.New("seerr: no server")
	}
	language := s.host.Language()
	switch method {
	case "browse":
		page, err := c.browse(ctx, a.List, a.Page, language)
		return told(s, c, page, err)
	case "search":
		page, err := c.search(ctx, a.Text, a.Page, language)
		return told(s, c, page, err)
	case "title":
		title, err := c.title(ctx, a.Kind, a.ID, language)
		return told(s, c, title.detail(a.Kind, language), err)
	case "ratings":
		// They come from other sites: a failure says nothing of Seerr.
		ratings, err := c.ratings(ctx, a.Kind, a.ID)
		s.log("ratings", err)
		return ratings, err
	case "requests":
		page, err := s.requests(ctx, c, a.Page, language)
		return told(s, c, page, err)
	case "qualities":
		// They come from Radarr or Sonarr: a failure says nothing of Seerr.
		list, err := c.qualities(ctx, a.Kind)
		s.log("qualities", err)
		return list, err
	case "request":
		refusal, err := c.request(ctx, a.Kind, a.ID, a.Seasons, a.Quality)
		s.log("request", err)
		if refusal != "" {
			s.host.Log.Info("Seerr did not take a request", "reason", refusal)
		} else if err == nil {
			s.asked(a.Kind, a.ID)
		}
		return refusal, err
	case "cancel":
		done, err := c.cancel(ctx, a.ID)
		s.log("cancel", err)
		return done, err
	}
	return nil, fmt.Errorf("seerr: unknown method %q", method)
}

// told passes on what was read, and what it says of the server.
func told[T any](s *Service, c *client, answer T, err error) (any, error) {
	s.tell(c, err)
	if err != nil {
		return nil, err
	}
	return answer, nil
}

func (s *Service) log(what string, err error) {
	if err != nil {
		s.host.Log.Warn("Seerr did not answer", "to", what, "error", err)
	}
}

// requests gives their titles, which the server only numbers.
func (s *Service) requests(ctx context.Context, c *client, number int, language string) (RequestPage, error) {
	answer, err := c.requests(ctx, number)
	if err != nil {
		return RequestPage{}, err
	}
	page := RequestPage{Items: make([]Request, len(answer.Results)), Page: max(1, number), Pages: answer.PageInfo.Pages}
	var wait sync.WaitGroup
	slots := make(chan struct{}, atOnce)
	for i, d := range answer.Results {
		media := d.Media
		if media == nil {
			media = &mediaDTO{}
		}
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			title := s.name(ctx, c, nameKey{d.Type, media.TmdbID, language})
			title.Availability = availability(media.Status)
			page.Items[i] = d.request(title, media)
		})
	}
	wait.Wait()
	return page, ctx.Err()
}

// name asks for a title once. It has no name when that fails: the others show.
func (s *Service) name(ctx context.Context, c *client, key nameKey) Title {
	s.mu.Lock()
	title, known := s.names[key]
	s.mu.Unlock()
	if known {
		return title
	}
	detail, err := c.title(ctx, key.kind, key.id, key.language)
	if err != nil {
		s.log("title", err)
		return Title{Kind: key.kind, ID: key.id}
	}
	title = detail.title(key.kind)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == c {
		if len(s.names) >= maxNames {
			clear(s.names)
		}
		s.names[key] = title
	}
	return title
}

// Tool implements module.Service: the assistant has none here.
func (s *Service) Tool(string) module.Tool { return module.Tool{} }
