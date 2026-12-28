package main

import (
	"net/url"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/internal/apps"
)

// pageLoaded is told once the page of a window has loaded.
var pageLoaded = events.Windows.WebViewNavigationCompleted

// pageStream is a window of Wails.
type pageStream struct{ window *application.WebviewWindow }

func (s *screen) openStream(id int, query url.Values) (stream, error) {
	return pageStream{s.attached(s.options("stream"+strconv.Itoa(id), "Twitch", "stream", query))}, nil
}

func (p pageStream) handle() uintptr          { return apps.Handle(p.window.NativeWindow()) }
func (p pageStream) close()                   { p.window.Close() }
func (p pageStream) click(x, y float64) error { return click(p.handle(), x, y) }
func (p pageStream) confirm() (bool, error)   { return confirm(p.handle()) }

// join has nothing to do: all the pages are in one browser, where they hear each other.
func (s *server) join() {}

func joins(string) bool { return false }
