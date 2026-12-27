package update

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const (
	tick          = time.Minute
	checkInterval = 24 * time.Hour
	retryInterval = time.Hour
	// quietTicks is for how many minutes in a row nobody must use the TV.
	quietTicks = 30
	// A longer gap means that the PC slept: somebody has just woken it up.
	sleepGap = 3 * time.Minute
)

// Status is what the settings screen shows.
type Status string

// Every Status.
const (
	StatusOff         Status = "off" // a development build, or not installed
	StatusCurrent     Status = "current"
	StatusChecking    Status = "checking"
	StatusDownloading Status = "downloading"
	StatusReady       Status = "ready"
	StatusInstalling  Status = "installing"
	StatusOffline     Status = "offline" // cannot check or download
	StatusFailed      Status = "failed"  // cannot install Available
)

// State is a Status with the versions it is about.
type State struct {
	Status    Status `json:"status"`
	Current   string `json:"current"`
	Available string `json:"available"`
	Notes     Notes  `json:"notes"` // of Available, null when unknown
}

// Host is what the service needs from the launcher.
type Host struct {
	Changed func()
	// Automatic reports whether to install without asking.
	Automatic func() bool
	// Quiet reports whether nobody has used the TV for a minute and nothing plays.
	Quiet func() bool
	// KeepAwake delays sleep a little, or a PC that sleeps would never update.
	KeepAwake func()
	// Install returns when the new version is in place, for the launcher to
	// restart, or with an error when the previous one still is. Without it, there
	// are no updates.
	Install func(ctx context.Context, version string) error
	Restart func()
}

type releases interface {
	latest(ctx context.Context) (Manifest, []byte, error)
	fetch(ctx context.Context, m Manifest, description []byte) error
	notes(ctx context.Context, version string) (Notes, error)
	clean()
}

// Service keeps the program up to date.
type Service struct {
	releases releases
	host     Host
	log      *slog.Logger
	wake     chan struct{}

	mu     sync.Mutex
	state  State
	asked  bool   // by the user, to do the next step now
	failed string // version that must not be installed again by itself
}

// New downloads releases in dir. last is how the previous installation went.
func New(dir string, last Result, host Host, log *slog.Logger) *Service {
	s := &Service{host: host, log: log, wake: make(chan struct{}, 1), state: State{Status: StatusOff, Current: Version}}
	if Enabled() && host.Install != nil {
		s.releases = newClient(dir)
		s.state.Status = StatusCurrent
	}
	if last.Error != "" {
		s.failed = last.Version
	}
	return s
}

// State returns the current state.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Continue does the next step now: check, or install what is ready.
func (s *Service) Continue() {
	s.mu.Lock()
	s.asked = true
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run works until ctx ends.
func (s *Service) Run(ctx context.Context) {
	if s.releases == nil {
		return
	}
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	var nextCheck time.Time
	last, quiet := now(), 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
		s.mu.Lock()
		asked := s.asked
		s.asked = false
		status, version, failed := s.state.Status, s.state.Available, s.failed
		s.mu.Unlock()

		at := now()
		slept := at.Sub(last) > sleepGap
		last = at
		installable := status == StatusReady || status == StatusFailed
		switch {
		case asked && installable:
			s.install(ctx, version)
		case asked, !at.Before(nextCheck):
			nextCheck = at.Add(checkInterval)
			if !s.check(ctx) {
				nextCheck = at.Add(retryInterval)
			}
			last = now() // a slow download is not sleep
		case !s.host.Automatic() || status != StatusReady || version == failed || slept || !s.host.Quiet():
			quiet = 0
		default:
			s.host.KeepAwake()
			if quiet++; quiet >= quietTicks {
				quiet = 0
				s.install(ctx, version)
			}
		}
	}
}

// now drops the monotonic clock, which may stop while the PC sleeps.
func now() time.Time { return time.Now().Round(0) }

func (s *Service) check(ctx context.Context) (ok bool) {
	// What is ready stays so if GitHub cannot be reached.
	before := s.State()
	usable := before.Status == StatusReady || before.Status == StatusFailed
	if !usable {
		s.set(StatusChecking, "")
	}
	m, description, err := s.releases.latest(ctx)
	switch {
	case errors.Is(err, errNoRelease), err == nil && !Newer(m.Version, Version):
		s.releases.clean()
		s.set(StatusCurrent, "")
		return true
	case err == nil && usable && m.Version == before.Available:
		return true
	case err == nil:
		s.set(StatusDownloading, m.Version)
		if err = s.releases.fetch(ctx, m, description); err == nil {
			s.log.Info("update ready", "version", m.Version)
			notes, err := s.releases.notes(ctx, m.Version)
			if err != nil {
				s.log.Warn("no release notes", "version", m.Version, "error", err)
			}
			s.mu.Lock()
			s.state.Notes = notes
			failed := s.failed == m.Version
			s.mu.Unlock()
			if failed {
				s.set(StatusFailed, m.Version)
			} else {
				s.set(StatusReady, m.Version)
			}
			return true
		}
		usable = false // the files may be half replaced
	}
	if ctx.Err() != nil {
		return false
	}
	s.log.Warn("cannot update", "error", err)
	if !usable {
		s.set(StatusOffline, "")
	}
	return false
}

func (s *Service) install(ctx context.Context, version string) {
	s.log.Info("installing an update", "version", version)
	s.set(StatusInstalling, version)
	err := s.host.Install(ctx, version)
	if err == nil {
		s.host.Restart()
		return
	}
	if ctx.Err() != nil {
		return
	}
	s.log.Error("update not installed", "version", version, "error", err)
	s.mu.Lock()
	s.failed = version
	s.mu.Unlock()
	s.set(StatusFailed, version)
}

func (s *Service) set(status Status, available string) {
	s.mu.Lock()
	if s.state.Available != available {
		s.state.Notes = nil
	}
	s.state.Status, s.state.Available = status, available
	s.mu.Unlock()
	s.host.Changed()
}
