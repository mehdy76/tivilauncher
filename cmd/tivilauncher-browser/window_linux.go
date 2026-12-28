package main

import (
	_ "embed"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/jezek/xgb/xproto"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/webview"
	"tivilauncher/internal/x11"
)

// The window holds a page of ours, black, which has the keyboard, and the window of
// Chrome, put inside it by internal/webview, which covers the page and never has the
// keyboard. Sites have no way to our page: they are in another browser.

//go:embed keys_linux.html
var keysPage []byte

const (
	pathKeys  = "/keys.html"
	pathKey   = "/key"
	pathFocus = "/focus"
	maxText   = 16
)

// pages are those of our two windows. Wails serves them to these windows alone.
func pages(d *driver) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case pathKeys:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(keysPage)
		case pathKey:
			if r.Method != http.MethodPost || !d.typed(r) {
				http.Error(w, "not a key", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case pathFocus:
			if s, ok := d.page.(*screen); ok {
				s.keepKeyboard()
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			d.overlay.ServeHTTP(w, r)
		}
	})
}

// typed takes a key of the remote or of a keyboard, or a character.
func (d *driver) typed(r *http.Request) bool {
	query := r.URL.Query()
	if text := query.Get("text"); text != "" {
		if !utf8.ValidString(text) || len(text) > maxText || slices.ContainsFunc([]rune(text), unicode.IsControl) {
			return false
		}
		d.post(func() { d.char(text) })
		return true
	}
	name := query.Get("name")
	if directions[name] == "" && !slices.Contains([]string{keyEnter, keyEscape, keyBackspace, keyMenu}, name) {
		return false
	}
	up, repeat := query.Get("up") == "true", query.Get("repeat") == "true"
	d.post(func() { d.remote(name, repeat && !up, up) })
	return true
}

// fill says what the window holds.
func (s *screen) fill(options *application.WebviewWindowOptions) {
	options.URL = pathKeys
	options.DefaultContextMenuDisabled = true
}

// follow opens the browser once the window is there, and ends it with the program.
func (s *screen) follow() {
	var once sync.Once
	s.host.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		once.Do(func() {
			application.InvokeAsync(func() { s.fail(s.attach(s.handle())) })
		})
	})
	s.app.OnShutdown(s.detach)
}

// keepKeyboard gives the keyboard back to our page, unless another program has it.
func (s *screen) keepKeyboard() {
	if apps.InFront() && apps.Foreground() != s.handle() {
		s.driver.warn("take the keyboard back", apps.Focus(s.handle()))
	}
}

// onThread runs what the page tells on the thread of the windows.
func onThread(f func()) { application.InvokeAsync(f) }

// density is how many pixels of the screen make one of a page that fills it. It must be
// known when the browser starts: pages then get images of the right size.
var density = 1.0

// chromium are more options of the browser.
func chromium(window uintptr) string {
	c, err := x11.Shared()
	if err == nil {
		if screen, err := c.Screen(xproto.Window(window)); err == nil && screen.Right > screen.Left {
			density = float64(screen.Right-screen.Left) / comfortable
		}
	}
	return "--force-device-scale-factor=" + strconv.FormatFloat(density, 'f', 4, 64)
}

func dpi(uintptr) uint32 { return uint32(96*density + 0.5) }

// giveKeyboard takes it back from the window of Chrome, a part of ours.
func giveKeyboard(window uintptr) {
	if c, err := x11.Shared(); err == nil {
		xproto.SetInputFocus(c.Conn, xproto.InputFocusParent, xproto.Window(window), xproto.TimeCurrentTime)
	}
}

// inside is the rectangle of a window that a page can fill.
func inside(window uintptr) webview.Rect {
	c, err := x11.Shared()
	if err != nil {
		return webview.Rect{}
	}
	r, err := c.Rect(xproto.Window(window))
	if err != nil {
		return webview.Rect{}
	}
	return webview.Rect{Right: r.Right - r.Left, Bottom: r.Bottom - r.Top}
}
