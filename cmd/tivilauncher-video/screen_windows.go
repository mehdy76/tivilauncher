package main

import (
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/internal/apps"
)

// transparencyPoll is how often to look at what the launcher chose for the small pictures.
const transparencyPoll = 500 * time.Millisecond

// screen is what shows, from the bottom: the host, the only window that the launcher
// sees, black, and the one that has the keyboard; the picture, for mpv; and the page,
// transparent, with the menus.
type screen struct {
	app      *application.App
	log      *slog.Logger
	address  func(role string) string
	windowed bool // a normal window, for development

	host *application.WebviewWindow

	mu      sync.Mutex
	picture uintptr
	menus   *application.WebviewWindow
}

func newScreen(app *application.App, log *slog.Logger, windowed bool, address func(role string) string) *screen {
	s := &screen{app: app, log: log, address: address, windowed: windowed}
	options := s.options("player", "host")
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

func (s *screen) options(name, role string) application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name: name, Title: "TiviLauncher", URL: s.address(role),
		Width: 1600, Height: 900, // smaller, the page would take it for a corner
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

// open shows the picture and the menus over the host, and returns the window for mpv.
func (s *screen) open() (picture uintptr, err error) {
	application.InvokeSync(func() { picture, err = newPicture(s.handle()) })
	if err != nil {
		return 0, err
	}
	options := s.options("menus", "overlay")
	options.BackgroundType = application.BackgroundTypeTransparent
	options.BackgroundColour = application.NewRGBA(0, 0, 0, 0)
	options.Windows.HiddenOnTaskbar = true
	options.ShowInactive = true
	menus := s.app.Window.NewWithOptions(options)
	s.warn("attach the menus", apps.Attach(uintptr(menus.NativeWindow()), s.handle()))
	s.warn("prepare the menus", apps.Overlay(uintptr(menus.NativeWindow())))
	menus.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		// Wails says so, then puts the window below all the others.
		application.InvokeSync(func() {})
		s.lay()
	})
	s.mu.Lock()
	s.picture, s.menus = picture, menus
	s.mu.Unlock()
	apps.SetPicture(s.handle(), 0, picture)
	s.lay()
	go s.followTransparency()
	return picture, nil
}

func (s *screen) followTransparency() {
	last := apps.Transparency(s.handle())
	for range time.Tick(transparencyPoll) {
		if now := apps.Transparency(s.handle()); now != last {
			last = now
			s.lay()
		}
	}
}

// lay puts the picture and the menus where the host is.
func (s *screen) lay() {
	s.mu.Lock()
	defer s.mu.Unlock()
	host := s.handle()
	if host == 0 || s.menus == nil {
		return
	}
	menus := uintptr(s.menus.NativeWindow())
	small := !s.windowed && apps.Small(host)
	// The menus too in a corner, where they are hidden: the page then closes them.
	s.warn("move the menus", apps.Lay(menus, host, 0, 0, 0, 1, 1))
	under := menus
	if small {
		apps.Hide(menus) // the one of Wails would leave the page asleep afterwards
		// The launcher puts the windows above everything: to go below the menus while it does
		// would take the host back down.
		under = 0
	} else {
		apps.ShowBehind(menus)
	}
	s.warn("move the picture", apps.Lay(s.picture, host, under, 0, 0, 1, 1))
	s.fade(small)
}

// fade needs s.mu. In a corner, what is behind must be seen through the picture, and
// not the black host.
func (s *screen) fade(small bool) {
	transparency, hidden := 0, 0
	if small {
		transparency = apps.Transparency(s.handle())
	}
	if transparency > 0 {
		hidden = 100
	}
	if !s.windowed {
		s.warn("fade the host", apps.Fade(s.handle(), hidden))
	}
	s.warn("fade the picture", apps.Fade(s.picture, transparency))
}

// focus gives the keyboard back to the host, unless another program has it.
func (s *screen) focus() {
	if apps.InFront() {
		s.warn("take the keyboard back", apps.Focus(s.handle()))
	}
}
