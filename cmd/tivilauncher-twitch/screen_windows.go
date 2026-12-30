package main

import (
	"log/slog"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/internal/apps"
)

// launcherPoll is how often to look at what the launcher tells: how transparent the small
// pictures are, and whether to rest.
const launcherPoll = 200 * time.Millisecond

// screen is what shows. Twitch stops a player as soon as anything of its page covers
// it, so each stream has a window of its own, and so has the page above them, which
// draws the chat and the menus. All belong to the host, the only window that the
// launcher sees: black, and the one that has the keyboard.
type screen struct {
	app      *application.App
	log      *slog.Logger
	address  func(role string, more url.Values) string
	windowed bool // a normal window, for development
	// rest pauses all the streams, or lets them go on. It is false when the page could
	// not be told.
	rest func(yes bool) bool

	host *application.WebviewWindow

	mu      sync.Mutex
	overlay *application.WebviewWindow
	parts   []part
	streams map[int]*application.WebviewWindow
}

func newScreen(app *application.App, log *slog.Logger, windowed bool, address func(string, url.Values) string) *screen {
	s := &screen{app: app, log: log, address: address, windowed: windowed, streams: make(map[int]*application.WebviewWindow)}
	options := s.options("player", "Twitch", "host", nil)
	if !windowed {
		options.StartState = application.WindowStateFullscreen
	}
	s.host = app.Window.NewWithOptions(options)
	cover := func(*application.WindowEvent) {
		if !windowed && !apps.Topmost(s.handle()) { // else the launcher has put it in a corner
			s.warn("fill the screen", apps.Cover(s.handle()))
		}
		s.lay()
	}
	s.host.OnWindowEvent(events.Common.WindowShow, cover)
	// Wails moves the window once more after showing it.
	s.host.OnWindowEvent(events.Windows.WebViewNavigationCompleted, cover)
	follow := func(*application.WindowEvent) { s.lay() }
	s.host.OnWindowEvent(events.Common.WindowDidMove, follow)
	s.host.OnWindowEvent(events.Common.WindowDidResize, follow)
	s.host.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { app.Quit() })
	return s
}

func (s *screen) options(name, title, role string, more url.Values) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name: name, Title: title, URL: s.address(role, more),
		Width: 1280, Height: 720,
		Frameless:                  true,
		BackgroundColour:           application.NewRGB(0, 0, 0),
		DefaultContextMenuDisabled: true,
	}
}

func (s *screen) handle() uintptr { return uintptr(s.host.NativeWindow()) }

func (s *screen) warn(what string, err error) {
	if err != nil {
		s.log.Warn("windows", "doing", what, "error", err)
	}
}

// attached opens a window that goes with the host, without the keyboard.
func (s *screen) attached(options application.WebviewWindowOptions) *application.WebviewWindow {
	options.Windows.HiddenOnTaskbar = true
	options.ShowInactive = true
	window := s.app.Window.NewWithOptions(options)
	s.warn("attach a window", apps.Attach(uintptr(window.NativeWindow()), s.handle()))
	window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		// Wails says so, then puts the window below all the others.
		application.InvokeSync(func() {})
		s.lay()
	})
	return window
}

// open shows the page above the streams.
func (s *screen) open(query url.Values) {
	options := s.options("overlay", "Twitch", "overlay", query)
	options.BackgroundType = application.BackgroundTypeTransparent
	options.BackgroundColour = application.NewRGBA(0, 0, 0, 0)
	overlay := s.attached(options)
	s.warn("prepare the menus", apps.Overlay(uintptr(overlay.NativeWindow())))
	s.mu.Lock()
	s.overlay = overlay
	s.mu.Unlock()
	s.lay()
	go s.followLauncher()
}

func (s *screen) followLauncher() {
	last, resting := apps.Transparency(s.handle()), false
	for range time.Tick(launcherPoll) {
		if now := apps.Resting(s.handle()); now != resting && s.rest(now) {
			resting = now
		}
		if now := apps.Transparency(s.handle()); now != last {
			last = now
			s.lay()
		}
	}
}

// arrange opens, moves and closes the streams, the first one being the main one.
// Those that stay go on playing.
func (s *screen) arrange(parts []part) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parts = parts
	wanted := make(map[int]bool)
	for _, p := range parts {
		wanted[p.ID] = true
		if s.streams[p.ID] != nil {
			continue
		}
		query := url.Values{"id": {strconv.Itoa(p.ID)}, p.Kind: {p.Value}}
		s.streams[p.ID] = s.attached(s.options("stream"+strconv.Itoa(p.ID), "Twitch", "stream", query))
	}
	s.place()
	for id, window := range s.streams {
		if !wanted[id] {
			delete(s.streams, id)
			window.Close()
		}
	}
}

func (s *screen) lay() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.place()
}

// place needs s.mu. In a corner, only the main stream shows: the others play behind
// it, for Twitch not to stop them.
func (s *screen) place() {
	host := s.handle()
	if host == 0 || s.overlay == nil {
		return
	}
	small := !s.windowed && apps.Small(host)
	// Wails centres the window without the taskbar, sometimes after we covered the screen.
	if !s.windowed && !small && !apps.Topmost(host) && !apps.Fills(host) {
		s.warn("fill the screen again", apps.Cover(host))
	}
	above := uintptr(s.overlay.NativeWindow())
	if small {
		apps.Hide(above) // the one of Wails would leave the page asleep afterwards
	} else {
		s.warn("move the menus", apps.Lay(above, host, 0, 0, 0, 1, 1))
		apps.ShowBehind(above)
	}
	order := fromTop(s.parts)
	if small {
		order = s.parts
	}
	for _, p := range order {
		handle := uintptr(s.streams[p.ID].NativeWindow())
		if small {
			p.X, p.Y, p.Width, p.Height = 0, 0, 1, 1
		}
		s.warn("move a stream", apps.Lay(handle, host, above, p.X, p.Y, p.Width, p.Height))
		above = handle
	}
	// The launcher may have put the windows above everything meanwhile: sorting them then
	// takes them all back down.
	if small && !apps.Topmost(host) && apps.Small(host) {
		s.warn("stay above", apps.OnTop(host))
	}
	s.fade(small)
	for i := range maxStreams {
		var picture uintptr
		if i < len(s.parts) {
			picture = uintptr(s.streams[s.parts[i].ID].NativeWindow())
		}
		apps.SetPicture(host, i, picture)
	}
}

// fade needs s.mu. In a corner, the windows are piled up: only the main stream must be
// seen through itself, and not the others, nor the black host.
func (s *screen) fade(small bool) {
	chosen := apps.Transparency(s.handle())
	hidden := 0
	if small && chosen > 0 {
		hidden = 100
	}
	if !s.windowed {
		s.warn("fade the host", apps.Fade(s.handle(), hidden))
	}
	for i, p := range s.parts {
		transparency := 0
		switch {
		case small && i == 0, !small && p.over(s.parts[0]):
			transparency = chosen
		case small:
			transparency = hidden
		}
		s.warn("fade a stream", apps.Fade(uintptr(s.streams[p.ID].NativeWindow()), transparency))
	}
}

// click presses a place of a stream: its play button, or where the user clicked.
func (s *screen) click(id int, x, y float64) {
	s.mu.Lock()
	window := s.streams[id]
	s.mu.Unlock()
	if window != nil {
		s.warn("press a stream", click(uintptr(window.NativeWindow()), x, y))
	}
}

// confirm accepts the warning that Twitch shows before some channels.
func (s *screen) confirm(id int) {
	s.mu.Lock()
	window := s.streams[id]
	s.mu.Unlock()
	if window != nil {
		_, err := confirm(uintptr(window.NativeWindow()))
		s.warn("confirm the content", err)
	}
}

// focus gives the keyboard back to the host, unless another program has it.
func (s *screen) focus() {
	if apps.InFront() {
		s.warn("take the keyboard back", apps.Focus(s.handle()))
	}
}
