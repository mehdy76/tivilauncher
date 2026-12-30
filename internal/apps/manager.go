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
	// closeTimeout is how long an application asked to close may take, and
	// killTimeout how long its window may outlive it.
	closeTimeout = 3 * time.Second
	killTimeout  = time.Second
	closePoll    = 50 * time.Millisecond
)

// patience is how long an application may take.
type patience struct{ window, exit, end time.Duration }

// Steam may update itself or ask to sign in before its window shows, hands over to the
// one already running, and saves the games online before it exits.
func patienceFor(app config.App) patience {
	if app.Steam() {
		return patience{window: 3 * time.Minute, exit: 30 * time.Second, end: 20 * time.Second}
	}
	return patience{window: windowTimeout, exit: exitGrace, end: closeTimeout}
}

var (
	// ErrUnknown means no application has the given identifier.
	ErrUnknown = errors.New("unknown application")
	// ErrNoWindow means that the application has no window to move.
	ErrNoWindow = errors.New("the application has no window")
)

// Place is where the window of an application goes.
type Place string

const (
	Full        Place = "full"
	TopLeft     Place = "top-left"
	TopRight    Place = "top-right"
	BottomLeft  Place = "bottom-left"
	BottomRight Place = "bottom-right"
)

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
	prompt(app config.App) window // that needs an answer before the one of find shows
	busy(app config.App) bool     // it goes on, even without a window
	focus(w window) bool
	place(w window, p Place) error // without focus
	strays(w window, p Place) bool
	game(app config.App) window   // that Steam runs
	lift(w window) error          // above the others, once
	sink(w window) error          // below them
	onTop(w window) error         // above them, for good
	ask(app config.App)           // to close, all its windows
	owner(app config.App) process // of its window, never nil
}

// process is a started application, children included, or the only process that
// owns the window of an application started by somebody else.
type process interface {
	exited() bool
	kill()    // ends all of it
	release() // stops tracking it, without ending it
}

// Manager runs applications. Its methods are safe for concurrent use.
type Manager struct {
	sys system
	log *slog.Logger
	// changed and closed are called without any lock held.
	changed func()
	closed  func(id string, wasActive bool)

	mu     sync.Mutex
	apps   []config.App
	states map[string]State
	runs   map[string]*run // applications starting or running
	active string          // application last brought to the front
}

// run is one life of an application, from Open until its window is gone.
type run struct {
	adopted bool               // it opened by itself: see Adopt
	cancel  context.CancelFunc // gives up on starting it
	once    sync.Once
	stop    chan struct{} // closed to ask for its end
	done    chan struct{} // closed when it can be opened again
}

// NewManager returns a manager for apps. changed is called after every state
// change, and closed when the window of any application has gone, whoever closed
// it. wasActive tells whether it was the last one brought to the front. The
// application may have been opened again by the time closed is called.
func NewManager(list []config.App, log *slog.Logger, changed func(), closed func(id string, wasActive bool)) *Manager {
	return newManager(list, newSystem(), log, changed, closed)
}

func newManager(list []config.App, sys system, log *slog.Logger, changed func(), closed func(id string, wasActive bool)) *Manager {
	m := &Manager{
		apps: list, sys: sys, log: log, changed: changed, closed: closed,
		states: make(map[string]State), runs: make(map[string]*run),
	}
	for _, app := range list {
		m.states[app.ID] = State{ID: app.ID, Status: StatusIdle}
	}
	return m
}

// Replace changes the applications. One that is open goes on as it was started: the
// caller closes it first when its program is another one.
func (m *Manager) Replace(list []config.App) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.apps = list
	states := make(map[string]State)
	for _, app := range list {
		state, known := m.states[app.ID]
		if !known {
			state = State{ID: app.ID, Status: StatusIdle}
		}
		states[app.ID] = state
	}
	m.states = states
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
		if w := m.front(app); w != 0 {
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
	r := &run{cancel: cancel, stop: make(chan struct{}), done: make(chan struct{})}
	m.runs[id] = r
	m.states[id] = State{ID: id, Status: StatusStarting}
	m.mu.Unlock()

	m.changed()
	go m.run(ctx, app, r)
	return nil
}

// Adopt follows an application that opened a window by itself, without starting it or
// giving it the front.
func (m *Manager) Adopt(id string) error {
	app, ok := m.lookup(id)
	if !ok {
		return ErrUnknown
	}
	if m.sys.find(app) == 0 {
		return ErrNoWindow
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{adopted: true, cancel: cancel, stop: make(chan struct{}), done: make(chan struct{})}
	m.mu.Lock()
	if m.runs[id] != nil {
		m.mu.Unlock()
		cancel()
		return nil
	}
	m.runs[id] = r
	m.states[id] = State{ID: id, Status: StatusStarting}
	m.mu.Unlock()
	go m.run(ctx, app, r)
	return nil
}

// OpenWith does the same with something to show, which args name. An instance
// already running gets them from a second one, which must then end by itself:
// only for applications known to work that way.
func (m *Manager) OpenWith(id string, args ...string) error {
	err := m.Tell(id, args...)
	if errors.Is(err, ErrNoWindow) {
		return m.Open(id, args...)
	}
	if err != nil {
		return err
	}
	return m.Open(id)
}

// Tell gives args to an instance already running, as OpenWith does, but leaves it
// where it is.
func (m *Manager) Tell(id string, args ...string) error {
	app, ok := m.lookup(id)
	if !ok {
		return ErrUnknown
	}
	if m.sys.find(app) == 0 {
		return ErrNoWindow
	}
	app.Args = append(slices.Clone(app.Args), args...)
	proc, err := m.sys.start(app)
	if err != nil {
		return err
	}
	proc.release()
	return nil
}

// Close ends an application, whoever started it, and waits until it can be
// opened again. It is asked to close first, and ended when it does not. One that
// is starting is cancelled. The caller must not hold a lock that changed takes.
func (m *Manager) Close(id string) {
	app, ok := m.lookup(id)
	if !ok {
		return
	}
	m.mu.Lock()
	r := m.runs[id]
	m.mu.Unlock()
	if r == nil {
		if m.sys.find(app) != 0 { // opened by hand
			m.end(app, nil)
		}
		return
	}
	r.once.Do(func() {
		r.cancel()
		close(r.stop)
	})
	<-r.done
}

// Active returns the application last brought to the front, or "" once it has
// closed or the user has left it.
func (m *Manager) Active() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active
}

// Place moves the window of an application, without giving it the focus. In a
// corner it stays above the others. A game of Steam keeps its size: it comes above in
// full screen, and only Big Picture goes to a corner.
func (m *Manager) Place(id string, p Place) error {
	app, ok := m.lookup(id)
	if !ok {
		return ErrUnknown
	}
	w, game := m.sys.find(app), m.sys.game(app)
	if w == 0 && game == 0 {
		return ErrNoWindow
	}
	var errs []error
	if w != 0 {
		errs = append(errs, m.sys.place(w, p))
	}
	switch {
	case game == 0:
	case p == Full:
		errs = append(errs, m.sys.lift(game))
	default: // it would hide what takes the screen next
		errs = append(errs, m.sys.sink(game))
	}
	return errors.Join(errs...)
}

// Strays reports whether the window of an application left the place it was given.
func (m *Manager) Strays(id string, p Place) bool {
	app, ok := m.lookup(id)
	if !ok {
		return false
	}
	w := m.sys.find(app)
	return w != 0 && m.sys.strays(w, p)
}

// Window returns the handle of the window of an application, 0 when it has none.
func (m *Manager) Window(id string) uintptr {
	app, ok := m.lookup(id)
	if !ok {
		return 0
	}
	return uintptr(m.sys.find(app))
}

// Front returns the window that the user looks at, 0 when there is none: the game that
// Steam runs, else the one of Window.
func (m *Manager) Front(id string) uintptr {
	app, ok := m.lookup(id)
	if !ok {
		return 0
	}
	return uintptr(m.front(app))
}

func (m *Manager) front(app config.App) window {
	if w := m.sys.game(app); w != 0 {
		return w
	}
	return m.sys.find(app)
}

// Exe returns the path of the program of an application.
func (m *Manager) Exe(id string) string {
	app, ok := m.lookup(id)
	if !ok {
		return ""
	}
	return exePath(app)
}

// LeaveApp is called when the user goes back to the home screen. An application
// still starting is cancelled, otherwise it would pop up over the home screen.
// It returns the application left, if any.
func (m *Manager) LeaveApp() (id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, m.active = m.active, ""
	for _, r := range m.runs {
		r.cancel() // does nothing once it has started
	}
	return id
}

func (m *Manager) lookup(id string) (config.App, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, app := range m.apps {
		if app.ID == id {
			return app, true
		}
	}
	return config.App{}, false
}

func (m *Manager) run(ctx context.Context, app config.App, r *run) {
	defer r.cancel()
	var w window
	var proc process
	var reason Reason
	if r.adopted {
		w = m.sys.find(app)
	} else {
		w, proc, reason = m.launch(ctx, app)
	}

	m.mu.Lock()
	// The window may have shown up just as the user was leaving.
	left := ctx.Err() != nil
	if left && proc != nil {
		proc.kill()
		w = 0
	}
	switch {
	case reason != "":
		m.states[app.ID] = State{ID: app.ID, Status: StatusError, Reason: reason}
	case w == 0:
		m.states[app.ID] = State{ID: app.ID, Status: StatusIdle}
	default:
		m.states[app.ID] = State{ID: app.ID, Status: StatusRunning}
		if !left && !r.adopted {
			m.active = app.ID
		}
	}
	if w == 0 {
		delete(m.runs, app.ID)
		close(r.done)
	}
	m.mu.Unlock()
	if w != 0 && !left && !r.adopted {
		m.focus(app, w)
	}
	m.changed()
	if w == 0 {
		return
	}

	stopped := m.watch(app, r.stop)
	switch {
	case stopped:
		m.end(app, proc)
	case app.Disposable && proc != nil:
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
	delete(m.runs, app.ID)
	close(r.done)
	m.mu.Unlock()
	m.log.Info("application closed", "app", app.ID)
	m.changed()
	m.closed(app.ID, wasActive)
}

// end closes the windows of an application and waits for its process, which may
// refuse a second instance until then. proc is nil when it was not started here.
func (m *Manager) end(app config.App, proc process) {
	if proc == nil {
		proc = m.sys.owner(app)
	}
	m.sys.ask(app)
	gone := func() bool { return m.sys.find(app) == 0 && (app.Disposable || proc.exited()) }
	closed := wait(gone, patienceFor(app).end)
	if closed && !app.Disposable {
		proc.release() // it may be installing its own update
		return
	}
	if !closed {
		m.log.Warn("application ended by force", "app", app.ID)
	}
	proc.kill()
	if !wait(func() bool { return m.sys.find(app) == 0 }, killTimeout) {
		m.log.Error("application still there", "app", app.ID)
	}
}

// wait returns whether condition came true in time.
func wait(condition func() bool, limit time.Duration) bool {
	for start := time.Now(); !condition(); time.Sleep(closePoll) {
		if time.Since(start) >= limit {
			return false
		}
	}
	return true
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

	limits := patienceFor(app)
	started := time.Now()
	var exitedAt time.Time
	var prompt window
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
			if app.Steam() && proc.exited() {
				// It gave way to another one, which has to be ended instead.
				proc.release()
				return w, nil, ""
			}
			return w, proc, ""
		}
		if w := m.sys.prompt(app); w != 0 && w != prompt {
			prompt = w
			m.log.Info("the application asks for something first", "app", app.ID)
			if err := m.sys.onTop(w); err != nil { // the home screen is above everything
				m.log.Warn("cannot show what it asks", "app", app.ID, "error", err)
			}
			m.focus(app, w)
		}
		if exitedAt.IsZero() && proc.exited() {
			exitedAt = time.Now()
		}
		reason := Reason("")
		switch {
		case !exitedAt.IsZero() && time.Since(exitedAt) >= limits.exit:
			reason = ReasonExited
		case time.Since(started) >= limits.window:
			reason = ReasonTimeout
		}
		if reason != "" {
			m.log.Error("no application window", "app", app.ID, "reason", string(reason))
			if app.Steam() {
				proc.release() // it may be updating itself, or waiting for a password
			} else {
				proc.kill()
			}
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
		if m.sys.find(app) == 0 && !m.sys.busy(app) {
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
