package weather

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const (
	refreshInterval = 15 * time.Minute
	firstRetry      = time.Minute // doubled up to refreshInterval
)

// State is what there is to show.
type State struct {
	Place    *Place    `json:"place"`    // null when none is chosen
	Forecast *Forecast `json:"forecast"` // null until the first one
	Failed   bool      `json:"failed"`   // the last try did, so the forecast is getting old
}

// Service follows the weather of one place.
type Service struct {
	client   client
	log      *slog.Logger
	changed  func()
	interval time.Duration
	retry    time.Duration
	wake     chan struct{}

	mu         sync.Mutex
	state      State
	generation int                // of the location, to drop late answers
	cancel     context.CancelFunc // of the request in progress
}

// New returns a service with no place, which sends nothing. changed is called
// after State has changed, possibly from several goroutines at once. Both log
// and changed may be nil.
func New(log *slog.Logger, changed func()) *Service {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if changed == nil {
		changed = func() {}
	}
	return &Service{
		client: newClient(), log: log, changed: changed,
		interval: refreshInterval, retry: firstRetry, wake: make(chan struct{}, 1),
	}
}

// Search finds places by name or postal code, in a language such as "fr". Too
// short a query finds nothing, without asking.
func (s *Service) Search(ctx context.Context, query, language string) ([]Place, error) {
	return s.client.search(ctx, query, language)
}

// State returns what there is to show. Its forecast must not be modified.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.state
	if state.Place != nil {
		place := *state.Place
		state.Place = &place
	}
	return state
}

// SetPlace chooses what to follow, or nothing with nil. It does not wait for the
// network. The forecast of another location is forgotten at once.
func (s *Service) SetPlace(place *Place) error {
	if place != nil {
		if !place.valid() {
			return errors.New("invalid coordinates")
		}
		chosen := *place
		place = &chosen
	}
	s.mu.Lock()
	old := s.state.Place
	if old == nil && place == nil || old != nil && place != nil && *old == *place {
		s.mu.Unlock()
		return nil
	}
	moved := old == nil || place == nil || query(*old).Encode() != query(*place).Encode()
	s.state.Place = place
	if moved {
		s.generation++
		s.state.Forecast, s.state.Failed = nil, false
		if s.cancel != nil {
			s.cancel()
		}
	}
	s.mu.Unlock()
	if moved {
		s.Refresh()
	}
	s.changed()
	return nil
}

// Refresh asks for a new forecast now, after a sleep or a return of the network
// for example. It does nothing without a place.
func (s *Service) Refresh() {
	select {
	case s.wake <- struct{}{}:
	default: // already asked
	}
}

// Run keeps the forecast up to date until ctx is done. Call it once.
func (s *Service) Run(ctx context.Context) {
	retry := s.retry
	for ctx.Err() == nil {
		var next <-chan time.Time // never, without a place
		switch asked, err := s.refresh(ctx); {
		case !asked:
		case err != nil:
			next = time.After(retry)
			retry = min(2*retry, s.interval)
		default:
			next = time.After(s.interval)
			retry = s.retry
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-next:
		}
	}
}

// refresh asks once. asked is false when there was nothing to ask, or when the
// answer no longer matters.
func (s *Service) refresh(ctx context.Context) (asked bool, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.state.Place == nil {
		s.mu.Unlock()
		return false, nil
	}
	place, generation := *s.state.Place, s.generation
	s.cancel = cancel
	select {
	case <-s.wake: // this request answers it
	default:
	}
	s.mu.Unlock()

	forecast, airErr, err := s.client.forecast(ctx, place)

	s.mu.Lock()
	s.cancel = nil
	// A request stopped on purpose is not a failure.
	if generation != s.generation || errors.Is(ctx.Err(), context.Canceled) {
		s.mu.Unlock()
		return false, nil
	}
	changed := true
	if err != nil {
		changed = !s.state.Failed
		s.state.Failed = true
	} else {
		forecast.Updated = time.Now()
		s.state.Forecast, s.state.Failed = forecast, false
	}
	s.mu.Unlock()
	if err != nil {
		s.log.Warn("weather not refreshed", "error", err)
	}
	if airErr != nil {
		s.log.Warn("air quality not refreshed", "error", airErr)
	}
	if changed {
		s.changed()
	}
	return true, err
}
