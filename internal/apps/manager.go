// Package apps starts, focuses and watches the external applications of the
// launcher.
package apps

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/config"
)

// Status is where an application stands, as seen from the home screen.
type Status string

// Reason explains StatusError. The frontend owns the wording.
type Reason string

const (
	StatusIdle     Status = "idle"
	StatusStarting Status = "starting"
	StatusRunning  Status = "running"
	StatusError    Status = "error"

	ReasonNotInstalled Reason = "not-installed"
	ReasonLaunchFailed Reason = "launch-failed"
	ReasonExited       Reason = "exited"
	ReasonTimeout      Reason = "timeout"
)

const (
	windowTimeout = 15 * time.Second
	startPoll     = 100 * time.Millisecond
	watchPoll     = 300 * time.Millisecond
	// exitGrace covers programs that hand over to another process and exit.
	exitGrace = 2 * time.Second
	// goneAfter is how many polls in a row must miss the window: some players
	// recreate it when they switch to full screen.
	goneAfter = 4
)

// ErrUnknown means no application has the given identifier.
var ErrUnknown = errors.New("unknown application")

// State is the current state of one application.
type State struct {
	ID     string
	Status Status
	Reason Reason
}

// window is an opaque native handle, 0 meaning none.
type window uintptr

// system is what the manager needs from Windows.
type system interface {
	installed(app config.App) bool
	start(app config.App) (process, error)
	find(app config.App) window
	focus(w window) bool
}

// process is a started application, children included.
type process interface {
	exited() bool
	kill()    // ends the whole tree
	release() // stops tracking it, without ending it
}

// Manager runs applications. Its methods are safe for concurrent use.
type Manager struct {
	apps []config.App
	sys  system
	log  *slog.Logger
	// changed and closed are called without any lock held.
	changed func()
	closed  func()

	mu     sync.Mutex
	states map[string]State
	cancel map[string]context.CancelFunc // applications being started
	stop   map[string]*stopper           // running applications started here
	active string                        // application last brought to the front
}

// NewManager returns a manager for apps. changed is called after every state
// change, and closed when the application on screen goes away by itself.
func NewManager(list []config.App, log *slog.Logger, changed, closed func()) *Manager {
	return newManager(list, newSystem(), log, changed, closed)
}

func newManager(list []config.App, sys system, log *slog.Logger, changed, closed func()) *Manager {
	m := &Manager{
		apps: list, sys: sys, log: log, changed: changed, closed: closed,
		states: make(map[string]State), cancel: make(map[string]context.CancelFunc),
		stop: make(map[string]*stopper),
	}
	for _, app := range list {
		m.states[app.ID] = State{ID: app.ID, Status: StatusIdle}
	}
	return m
}

// States returns the state of every application, in configuration order.
func (m *Manager) States() []State {
	m.mu.Lock()
	defer m.mu.Unlock()
	states := make([]State, len(m.apps))
	for i, app := range m.apps {
		states[i] = m.states[app.ID]
	}
	return states
}

// Open starts an application, or brings back the instance already running. It
// returns at once; progress shows in States. An instance already running ignores
// extraArgs.
func (m *Manager) Open(id string, extraArgs ...string) error {
	app, ok := m.lookup(id)
	if !ok {
		return ErrUnknown
	}
	app.Args = append(slices.Clone(app.Args), extraArgs...)
	m.mu.Lock()
	switch m.states[id].Status {
	case StatusStarting:
		m.mu.Unlock()
		return nil
	case StatusRunning:
		if w := m.sys.find(app); w != 0 {
			m.active = id
			m.mu.Unlock()
			m.log.Info("application brought back", "app", id)
			m.focus(app, w)
			return nil
		}
		// Its window just closed; the watcher is about to report it.
		m.mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel[id] = cancel
	m.states[id] = State{ID: id, Status: StatusStarting}
	m.mu.Unlock()

	m.changed()
	go m.run(ctx, app)
	return nil
}

// OpenWith does the same with something to show, which args name. An instance
// already running gets them from a second one, which must then end by itself:
// only for applications known to work that way.
func (m *Manager) OpenWith(id string, args ...string) error {
	app, ok := m.lookup(id)
	if !ok {
		return ErrUnknown
	}
	if m.sys.find(app) == 0 {
		return m.Open(id, args...)
	}
	app.Args = append(slices.Clone(app.Args), args...)
	proc, err := m.sys.start(app)
	if err != nil {
		return err
	}
	proc.release()
	return m.Open(id)
}

// Close ends a running application and waits until it can be opened again. It
// does nothing to an application that the manager did not start itself.
func (m *Manager) Close(id string) {
	m.mu.Lock()
	stop := m.stop[id]
	m.mu.Unlock()
	if stop == nil {
		return
	}
	stop.once.Do(func() { close(stop.request) })
	<-stop.done
}

type stopper struct {
	once    sync.Once
	request chan struct{}
	done    chan struct{}
}

// LeaveApp is called when the user goes back to the home screen. An application
// still starting is cancelled, otherwise it would pop up over the home screen.
// It returns the application left, if any.
func (m *Manager) LeaveApp() (id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, m.active = m.active, ""
	for _, cancel := range m.cancel {
		cancel()
	}
	return id
}

func (m *Manager) lookup(id string) (config.App, bool) {
	for _, app := range m.apps {
		if app.ID == id {
			return app, true
		}
	}
	return config.App{}, false
}

func (m *Manager) run(ctx context.Context, app config.App) {
	w, proc, reason := m.launch(ctx, app)
	stop := &stopper{request: make(chan struct{}), done: make(chan struct{})}

	m.mu.Lock()
	// The window may have shown up just as the user was leaving.
	left := ctx.Err() != nil
	if left && proc != nil {
		proc.kill()
		w = 0
	}
	m.cancel[app.ID]()
	delete(m.cancel, app.ID)
	switch {
	case reason != "":
		m.states[app.ID] = State{ID: app.ID, Status: StatusError, Reason: reason}
	case w == 0:
		m.states[app.ID] = State{ID: app.ID, Status: StatusIdle}
	default:
		m.states[app.ID] = State{ID: app.ID, Status: StatusRunning}
		if !left {
			m.active = app.ID
		}
		if proc != nil {
			m.stop[app.ID] = stop
		}
	}
	m.mu.Unlock()
	if w != 0 && !left {
		m.focus(app, w)
	}
	m.changed()
	if w == 0 {
		return
	}

	stopped := m.watch(app, stop.request)
	switch {
	case stopped || (app.Disposable && proc != nil):
		proc.kill()
	case proc != nil:
		// It may still be saving, or installing its own update.
		proc.release()
	}
	m.mu.Lock()
	wasActive := m.active == app.ID
	if wasActive {
		m.active = ""
	}
	m.states[app.ID] = State{ID: app.ID, Status: StatusIdle}
	delete(m.stop, app.ID)
	m.mu.Unlock()
	close(stop.done)
	m.log.Info("application closed", "app", app.ID)
	m.changed()
	if wasActive {
		m.closed()
	}
}

// launch returns the application's window, or a reason for failing, or neither
// when cancelled.
func (m *Manager) launch(ctx context.Context, app config.App) (window, process, Reason) {
	if w := m.sys.find(app); w != 0 {
		return w, nil, ""
	}
	if !m.sys.installed(app) {
		m.log.Error("application not found", "app", app.ID, "exe", app.Exe)
		return 0, nil, ReasonNotInstalled
	}
	proc, err := m.sys.start(app)
	if err != nil {
		m.log.Error("cannot start application", "app", app.ID, "error", err)
		return 0, nil, ReasonLaunchFailed
	}
	m.log.Info("application started", "app", app.ID)

	started := time.Now()
	var exitedAt time.Time
	ticker := time.NewTicker(startPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			m.log.Info("application start cancelled", "app", app.ID)
			proc.kill()
			return 0, nil, ""
		case <-ticker.C:
		}
		if w := m.sys.find(app); w != 0 {
			m.log.Info("application window found", "app", app.ID, "after", time.Since(started).String())
			return w, proc, ""
		}
		if exitedAt.IsZero() && proc.exited() {
			exitedAt = time.Now()
		}
		reason := Reason("")
		switch {
		case !exitedAt.IsZero() && time.Since(exitedAt) >= exitGrace:
			reason = ReasonExited
		case time.Since(started) >= windowTimeout:
			reason = ReasonTimeout
		}
		if reason != "" {
			m.log.Error("no application window", "app", app.ID, "reason", string(reason))
			proc.kill()
			return 0, nil, reason
		}
	}
}

// watch returns once the application has no window any more, or with true when
// asked to stop it.
func (m *Manager) watch(app config.App, stop <-chan struct{}) bool {
	limit := goneAfter
	if app.Disposable {
		limit = 1
	}
	for missed := 0; missed < limit; {
		select {
		case <-stop:
			return true
		case <-time.After(watchPoll):
		}
		if m.sys.find(app) == 0 {
			missed++
		} else {
			missed = 0
		}
	}
	return false
}

func (m *Manager) focus(app config.App, w window) {
	if !m.sys.focus(w) {
		m.log.Warn("Windows refused to bring the application to the front", "app", app.ID)
	}
}
