package apps

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/config"
	"tivilauncher/internal/x11"
)

// minWindowSide leaves out helper windows and splash remnants.
const minWindowSide = 200

const (
	// focusWait is how long the window manager may take to hand the keyboard over.
	focusWait = 500 * time.Millisecond
	focusPoll = 5 * time.Millisecond
)

// linuxSystem is the X server and the processes.
type linuxSystem struct {
	mu   sync.Mutex
	kept map[string][]*keptProcess // started here, by application
}

func newSystem() system { return &linuxSystem{kept: make(map[string][]*keptProcess)} }

// exePath returns the program of an application, which the configuration may give by its
// name only.
func exePath(app config.App) string {
	path, err := config.Expand(app.Exe)
	if err != nil {
		return app.Exe
	}
	return filepath.Clean(path)
}

// Installed reports whether the program of an application exists. Ours shows the views
// and the sites.
func Installed(app config.App) bool {
	return app.View != "" || app.URL != "" || newSystem().installed(app)
}

func (*linuxSystem) installed(app config.App) bool {
	path := exePath(app)
	info, err := os.Stat(path)
	return filepath.IsAbs(path) && err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// start runs an application so that nothing it starts can escape. All ends when the
// launcher goes away, except for Steam: a game may run, or a download.
func (s *linuxSystem) start(app config.App) (process, error) {
	p, err := startKept(exePath(app), app.Args, app.Steam())
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	running := slices.DeleteFunc(s.kept[app.ID], func(old *keptProcess) bool { return !old.running() })
	s.kept[app.ID] = append(running, p)
	return p, nil
}

// keepers returns the application of each keeper that runs.
func (s *linuxSystem) keepers() map[int]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	keepers := make(map[int]string)
	for id, list := range s.kept {
		for _, p := range list {
			if p.running() {
				keepers[p.keeper] = id
			}
		}
	}
	return keepers
}

// find looks for what the application was started from, then for its program, which
// covers an instance opened by hand, and last for the name that its windows give.
func (s *linuxSystem) find(app config.App) window {
	if app.Steam() {
		return bigPicture()
	}
	if found := s.windowsOf(app); len(found) > 0 {
		return window(found[0])
	}
	return 0
}

// windowsOf returns the main windows of an application, the most certain first, then the
// highest.
func (s *linuxSystem) windowsOf(app config.App) []xproto.Window {
	c, err := x11.Shared()
	if err != nil {
		return nil
	}
	var sure, likely []xproto.Window
	path, keepers := exePath(app), s.keepers()
	seen := make(map[int]match)
	for _, w := range c.Stacked() {
		if !isMainWindow(c, w) {
			continue
		}
		pid := c.PID(w)
		if pid == os.Getpid() {
			continue
		}
		m, known := seen[pid]
		if !known {
			if m = matchProcess(pid, app.ID, path, keepers); m == unknown && inSandbox(pid, app) {
				m = matches
			}
			seen[pid] = m
		}
		switch {
		case m == matches:
			sure = append(sure, w)
		case m == unknown && named(c.Class(w), app):
			likely = append(likely, w)
		}
	}
	return append(sure, likely...)
}

type match int

const (
	unknown match = iota
	matches
	other // of another application
)

// matchProcess tells whether a process is of an application: it is below its keeper, or
// it is its program, or one that it started.
func matchProcess(pid int, id, path string, keepers map[int]string) match {
	found := unknown
	for _, p := range ancestry(pid) {
		if owner, kept := keepers[p.pid]; kept {
			if owner == id {
				return matches
			}
			return other
		}
		if found == unknown && runs(p.pid, path) {
			found = matches
		}
	}
	return found
}

// names returns what the windows of an application may call themselves: its program, or
// its identifier for Flatpak and Snap.
func names(app config.App) []string {
	program := filepath.Base(app.Exe)
	if program == "flatpak" || program == "snap" {
		if i := slices.Index(app.Args, "run"); i >= 0 {
			for _, arg := range app.Args[i+1:] {
				if !strings.HasPrefix(arg, "-") {
					program = arg
					break
				}
			}
		}
	}
	list := []string{program}
	if strings.Count(program, ".") >= 2 { // org.example.Player
		list = append(list, program[strings.LastIndexByte(program, '.')+1:])
	}
	return list
}

// inSandbox reports whether a process is in the Flatpak of an application, whose group
// (cgroup) has its name: app-flatpak-org.example.Player-1234.scope.
func inSandbox(pid int, app config.App) bool {
	id := names(app)[0]
	if strings.Count(id, ".") < 2 {
		return false
	}
	group, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cgroup")
	return err == nil && isSandbox(string(group), id)
}

func isSandbox(group, id string) bool {
	// systemd writes a hyphen of the identifier so.
	return strings.Contains(group, "/app-flatpak-"+strings.ReplaceAll(id, "-", `\x2d`)+"-")
}

func named(class []string, app config.App) bool {
	return slices.ContainsFunc(names(app), func(name string) bool {
		return slices.ContainsFunc(class, func(c string) bool { return strings.EqualFold(c, name) })
	})
}

// ask sends the message of a window's own close button. The window manager is not asked
// to: it would ask the user about a program that does not answer.
func (s *linuxSystem) ask(app config.App) {
	if app.Steam() {
		stopSteam(app)
		return
	}
	c, err := x11.Shared()
	if err != nil {
		return
	}
	for _, w := range s.windowsOf(app) {
		_ = c.Tell(w, "WM_PROTOCOLS", uint32(c.Atom("WM_DELETE_WINDOW")), uint32(xproto.TimeCurrentTime))
	}
}

// ownerProcess is a process that the manager did not start.
type ownerProcess struct{ info } // pid 0 when it is not known

func (s *linuxSystem) owner(app config.App) process {
	if app.Steam() {
		p, _ := steamProcess()
		return &ownerProcess{p}
	}
	c, err := x11.Shared()
	if err != nil {
		return &ownerProcess{}
	}
	w := s.find(app)
	if w == 0 {
		return &ownerProcess{}
	}
	list := ancestry(c.PID(xproto.Window(w)))
	if len(list) == 0 {
		return &ownerProcess{}
	}
	// The program itself, when what shows the window is a part of it.
	owner, path := list[0], exePath(app)
	for _, p := range list {
		if runs(p.pid, path) {
			owner = p
		}
	}
	return &ownerProcess{owner}
}

func (p *ownerProcess) exited() bool {
	now, err := processInfo(p.pid)
	return p.pid == 0 || err != nil || now.started != p.started || now.dead
}

func (p *ownerProcess) kill() {
	if !p.exited() {
		killUnder(p.info, true)
	}
}

func (p *ownerProcess) release() {}

func isMainWindow(c *x11.Conn, w xproto.Window) bool {
	// A window that goes with another one, unless we made it so: see keepCorners.
	if c.Number(w, "WM_TRANSIENT_FOR") != 0 && c.Number(w, cornerProperty) == 0 {
		return false
	}
	if types := c.Numbers(w, "_NET_WM_WINDOW_TYPE"); len(types) > 0 &&
		!slices.Contains(types, uint32(c.Atom("_NET_WM_WINDOW_TYPE_NORMAL"))) &&
		!slices.Contains(types, uint32(c.Atom("_NET_WM_WINDOW_TYPE_DIALOG"))) {
		return false
	}
	if c.Iconic(w) {
		return true
	}
	r, err := c.Rect(w)
	return err == nil && r.Right-r.Left >= minWindowSide && r.Bottom-r.Top >= minWindowSide
}

func (*linuxSystem) focus(w window) bool { return Focus(uintptr(w)) == nil }

// Focus brings a window to the front.
func Focus(handle uintptr) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		if err := c.Activate(w); err != nil {
			return err
		}
		for start := time.Now(); c.Active() != w; time.Sleep(focusPoll) {
			if time.Since(start) >= focusWait {
				return errors.New("refused by the window manager: cannot change the foreground window")
			}
		}
		return nil
	})
}

// Foreground returns the window in front, 0 when there is none.
func Foreground() uintptr {
	c, err := x11.Shared()
	if err != nil {
		return 0
	}
	return uintptr(c.Active())
}

// InFront reports whether a window of this program has the foreground.
func InFront() bool {
	c, err := x11.Shared()
	if err != nil {
		return false
	}
	active := c.Active()
	return active != 0 && c.PID(active) == os.Getpid()
}
