package qbittorrent

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"tivilauncher/internal/module"
)

const (
	fastInterval = 2 * time.Second // while somebody looks
	slowInterval = time.Minute
)

// What State.Status can be, besides Refused and Banned. Empty when not set up.
const (
	Connecting = "connecting"
	Ready      = "ready"
	Offline    = "offline" // the torrents are the last ones known
)

// State is what there is to show. The password is not in it.
type State struct {
	URL      string    `json:"url"`
	User     string    `json:"user"`
	Status   string    `json:"status"`
	Updated  *string   `json:"updated"` // the last good answer, in RFC 3339
	Down     int64     `json:"down"`    // bytes per second, of all torrents
	Up       int64     `json:"up"`
	Total    int       `json:"total"` // how many there are, shown or not
	Torrents []Torrent `json:"torrents"`
}

// Service follows the downloads of one server.
type Service struct {
	log        *slog.Logger
	secret     module.Secret
	changed    func()
	shown      func() bool
	atHome     func() bool // a few of them show there
	fast, slow time.Duration
	wake       chan struct{}

	saving sync.Mutex // held while the secret is replaced, and before mu

	mu         sync.Mutex // never held while calling what the core gave
	state      State
	client     *client // nil until the secret is read
	marked     bool    // the secret says that the client was refused
	generation int     // of the client, to drop late answers
	cancel     context.CancelFunc
}

// New returns a service with no address, which sends nothing. changed is called
// after State has changed, and shown tells whether somebody looks.
func New(log *slog.Logger, secret module.Secret, changed func(), shown func() bool) *Service {
	return &Service{
		log: log, secret: secret, changed: changed, shown: shown, atHome: func() bool { return false }, fast: fastInterval, slow: slowInterval,
		wake: make(chan struct{}, 1), state: State{Torrents: []Torrent{}},
	}
}

// State returns what there is to show. It must not be modified.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// SetURL chooses the server, or none with "". It does not wait for the network.
func (s *Service) SetURL(address string) {
	s.mu.Lock()
	s.reset(address)
	s.mu.Unlock()
	s.changed()
	s.Refresh()
}

// reset forgets everything of the server before.
func (s *Service) reset(address string) {
	s.generation++
	if s.cancel != nil {
		s.cancel()
	}
	s.client, s.marked = nil, false
	s.state = State{URL: address, Torrents: []Torrent{}}
	if address != "" {
		s.state.Status = Connecting
	}
}

// Refresh asks now. It does not wait, and does not try again an account that was
// refused.
func (s *Service) Refresh() {
	select {
	case s.wake <- struct{}{}:
	default: // already asked
	}
}

// Connect follows another server if it works. See the function of the same name.
func (s *Service) Connect(ctx context.Context, l Login, save func(address string) error) string {
	s.saving.Lock()
	defer s.saving.Unlock()
	c, list, err := connect(ctx, s.secret, l, save)
	if err != nil {
		s.log.Warn("qBittorrent not connected", "error", err)
		return reasonOf(err)
	}
	s.mu.Lock()
	s.reset(c.URL)
	s.client, s.state.User = c, c.User
	s.received(list)
	s.mu.Unlock()
	s.changed()
	s.Refresh() // Run may be waiting for an address
	return ""
}

// Forget stops, and forgets the account.
func (s *Service) Forget() error {
	s.saving.Lock()
	defer s.saving.Unlock()
	err := s.secret.Delete()
	s.SetURL("")
	return err
}

// Pause stops a torrent, or starts it again.
func (s *Service) Pause(ctx context.Context, id string, on bool) error {
	s.mu.Lock()
	c := s.client
	s.mu.Unlock()
	if c == nil {
		return errors.New("qBittorrent is not connected")
	}
	defer s.Refresh()
	return c.pause(ctx, id, on)
}

// Run follows the server until ctx is done. Call it once.
func (s *Service) Run(ctx context.Context) {
	retry := s.fast
	for ctx.Err() == nil {
		switch s.poll(ctx) {
		case "":
			s.wait(ctx, 0)
		case Offline:
			s.wait(ctx, retry)
			retry = min(2*retry, s.slow)
		default:
			retry = s.fast
			s.wait(ctx, retry)
		}
	}
}

// wait returns when it is time to ask again: after fast if somebody looks (a glance at
// the home screen asks for less), even when
// they have just started to. 0 waits for Refresh only.
func (s *Service) wait(ctx context.Context, fast time.Duration) {
	last := time.Now()
	for {
		var tick <-chan time.Time
		if fast > 0 {
			tick = time.After(s.fast)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
			return
		case <-tick:
		}
		due := s.slow
		if s.shown() {
			due = min(fast, 5*s.fast) // they see it come back
		} else if s.atHome() {
			due = 5 * s.fast
		}
		if time.Since(last) >= due {
			return
		}
	}
}

// poll asks once, and returns the status, "" without a server.
func (s *Service) poll(ctx context.Context) string {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c, generation := s.follow(cancel)
	if c == nil {
		return s.State().Status
	}
	list, err := c.torrents(ctx)

	s.mu.Lock()
	if generation != s.generation || errors.Is(ctx.Err(), context.Canceled) {
		s.mu.Unlock()
		return Connecting // the answer no longer matters
	}
	s.cancel = nil
	before := s.state
	switch reason := reasonOf(err); reason {
	case "":
		s.received(list)
	case Refused, Banned:
		s.state.Status = reason
	default:
		s.state.Status = Offline
	}
	status := s.state.Status
	compared := s.state
	compared.Updated = before.Updated // alone, it is nothing new
	changed := !reflect.DeepEqual(before, compared)
	mark := status == Refused && c.User != "" && !s.marked
	s.mu.Unlock()

	if err != nil && status != before.Status {
		s.log.Warn("qBittorrent not followed", "error", err)
	}
	if mark {
		s.mark(generation, status)
	}
	if changed {
		s.changed()
	}
	return status
}

// follow returns the client for the account that is kept now: the settings window of
// the PC may have changed it.
func (s *Service) follow(cancel context.CancelFunc) (*client, int) {
	for {
		s.mu.Lock()
		generation, address := s.generation, s.state.URL
		s.mu.Unlock()
		if address == "" {
			return nil, 0
		}
		k, err := load(s.secret)
		s.mu.Lock()
		if generation != s.generation { // it may have been read before the change
			s.mu.Unlock()
			continue
		}
		select {
		case <-s.wake: // this request answers it
		default:
		}
		changed, first := false, s.client == nil
		switch {
		case !first && (err != nil || k.User != "" && k.URL != address):
			// Not readable now, or of the next address: the launcher starts again soon.
		case first || k.account != s.client.account && (k.User != "" || s.client.User != "") || s.marked && k.Stopped == "":
			if err != nil || k.URL != address {
				k = kept{account: account{URL: address}}
			}
			s.generation++
			s.client, s.marked = newClient(k.account, k.Stopped), k.Stopped != ""
			changed = s.state.User != k.User || s.state.Status != Connecting && k.Stopped == ""
			s.state.User = k.User
			if k.Stopped == "" {
				s.state.Status = Connecting
			}
		}
		s.cancel = cancel
		c, generation := s.client, s.generation
		s.mu.Unlock()
		if first && err != nil {
			s.log.Error("the account of qBittorrent cannot be read", "error", err)
		}
		if changed {
			s.changed()
		}
		return c, generation
	}
}

// received shows a good answer.
func (s *Service) received(list []torrent) {
	now := time.Now().UTC().Format(time.RFC3339)
	s.state.Status, s.state.Updated = Ready, &now
	s.state.Total, s.state.Torrents = len(list), choose(list)
	s.state.Down, s.state.Up = 0, 0
	for _, t := range list {
		s.state.Down += count(t.DlSpeed)
		s.state.Up += count(t.UpSpeed)
	}
}

// mark writes that the account was refused, unless it has changed since.
func (s *Service) mark(generation int, reason string) {
	s.saving.Lock()
	defer s.saving.Unlock()
	s.mu.Lock()
	c, late := s.client, generation != s.generation
	s.mu.Unlock()
	k, err := load(s.secret)
	if late || err != nil || k.account != c.account {
		return
	}
	k.Stopped = reason
	if err := k.save(s.secret); err != nil {
		s.log.Error("a refused account may be tried again after a restart", "error", err)
		return
	}
	s.mu.Lock()
	s.marked = generation == s.generation
	s.mu.Unlock()
}
