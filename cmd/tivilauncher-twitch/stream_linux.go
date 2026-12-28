package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/internal/webview"
)

// The streams play in Chrome or Chromium, one for each. WebKitGTK, which draws our own
// pages, would not do: Wails gives no way to let it play a sound without a click, nor to
// reach the page of Twitch within ours, where a question may wait for an answer.

// pageLoaded is told once the page of a window has loaded.
var pageLoaded = events.Linux.WindowLoadFinished

const (
	// leaving is how long the browser of a stream that closed may take to go.
	leaving = 8 * time.Second
	again   = 300 * time.Millisecond
	// answerTime is how long the page has to tell where its button is.
	answerTime = 3 * time.Second

	// What Twitch asks of a player, and how long a window may be smaller on its way.
	leastWidth, leastHeight = 400, 300
	passing                 = 500 * time.Millisecond

	profileName = "webview-twitch-"
	// playArguments let a stream start: there is no mouse to click "play" with.
	playArguments = "--autoplay-policy=no-user-gesture-required"
	// confirmWorld is where our script runs in the page of Twitch, out of its reach.
	confirmWorld = "tivilauncher"
)

// chromeStream is a browser in a window of ours.
type chromeStream struct {
	screen *screen
	window *holder
	place  int // of its data, among those of the streams

	mu     sync.Mutex
	view   *webview.View
	frames map[string]string // the sessions of the frames of other sites
	closed bool
}

// places are the numbers of the streams that are open: two browsers cannot share their data.
var places struct {
	sync.Mutex
	taken []int
}

func takePlace() int {
	places.Lock()
	defer places.Unlock()
	place := 0
	for slices.Contains(places.taken, place) {
		place++
	}
	places.taken = append(places.taken, place)
	return place
}

func leavePlace(place int) {
	places.Lock()
	defer places.Unlock()
	places.taken = slices.DeleteFunc(places.taken, func(p int) bool { return p == place })
}

func (s *screen) openStream(_ int, query url.Values) (stream, error) {
	c := &chromeStream{screen: s, frames: make(map[string]string)}
	window, err := newHolder(s.handle(), c.lay, s.lay)
	if err != nil {
		return nil, err
	}
	c.window, c.place = window, takePlace()
	if err := c.open(s.address("stream", query), time.Now().Add(leaving)); err != nil {
		c.close()
		return nil, err
	}
	window.show()
	s.app.OnShutdown(c.close)
	return c, nil
}

// open starts the browser, once that of the last stream in the same place has gone.
func (c *chromeStream) open(address string, until time.Time) error {
	retry := func(err error) bool {
		c.mu.Lock()
		defer c.mu.Unlock()
		if !webview.Busy(err) || c.closed || !time.Now().Before(until) {
			return false
		}
		time.AfterFunc(again, func() { c.screen.warn("open a stream again", c.open(address, until)) })
		return true
	}
	origin := address[:strings.Index(address, "/player.html")+1]
	err := webview.Open(webview.Options{
		Window: c.handle(), DataDir: filepath.Join(c.screen.dataDir, profileName+strconv.Itoa(c.place)), Arguments: playArguments, Muted: c.screen.windowed,
		Events: webview.Events{
			// Nothing but our page, with the player of Twitch inside.
			Starting: func(address string, frame bool) bool { return frame || strings.HasPrefix(address, origin) },
			Focused:  c.screen.focus,
			Crashed: func(gone bool) {
				c.screen.log.Error("the browser of a stream has stopped", "gone", gone)
				if view := c.shown(); view != nil && !gone {
					view.Reload()
				}
			},
		},
	}, func(view *webview.View, err error) {
		if err != nil {
			if !retry(err) {
				c.screen.log.Error("a stream does not open", "error", err)
			}
			return
		}
		c.opened(view, address)
	})
	if retry(err) {
		return nil
	}
	return err
}

func (c *chromeStream) opened(view *webview.View, address string) {
	c.mu.Lock()
	closed := c.closed
	c.view = view
	c.mu.Unlock()
	if closed {
		view.Close()
		return
	}
	s := c.screen
	s.warn("follow the frames", errors.Join(
		view.On("Target.attachedToTarget", func(_, event string) { c.attached(event) }),
		view.On("Target.detachedFromTarget", func(_, event string) { c.detached(event) }),
	))
	for method, asked := range map[string]string{
		"Target.setAutoAttach": `{"autoAttach":true,"waitForDebuggerOnStart":false,"flatten":true,"filter":[{"type":"iframe"}]}`,
		// Twitch pauses what the user does not look at, and the keyboard is elsewhere.
		"Emulation.setFocusEmulationEnabled": `{"enabled":true}`,
	} {
		view.Call("", method, asked, func(_ string, err error) { s.warn(method, err) })
	}
	c.lay(c.window.area())
	s.warn("open a stream", view.Navigate(address))
	s.focus()
}

func (c *chromeStream) shown() *webview.View {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.view
}

// lay gives the page the size of its window. Twitch stops for good a player that it finds
// too small, and a window that goes to a corner is so on its way: a size that small must last.
func (c *chromeStream) lay(area webview.Rect) {
	if !tooSmall(area) {
		c.resize(area)
		return
	}
	time.AfterFunc(passing, func() {
		if c.window.area() == area {
			c.resize(area)
		}
	})
}

func tooSmall(area webview.Rect) bool {
	return area.Right-area.Left < leastWidth || area.Bottom-area.Top < leastHeight
}

func (c *chromeStream) resize(area webview.Rect) {
	if view := c.shown(); view != nil {
		c.screen.warn("place the page of a stream", view.Lay(area, 1))
	}
}

func (c *chromeStream) handle() uintptr { return uintptr(c.window.id) }

func (c *chromeStream) close() {
	c.mu.Lock()
	closed, view := c.closed, c.view
	c.closed = true
	c.mu.Unlock()
	if closed {
		return
	}
	if view != nil {
		view.Close()
	}
	c.window.close()
	leavePlace(c.place)
}

type tab struct {
	Session string `json:"sessionId"`
	Target  struct {
		ID string `json:"targetId"`
	} `json:"targetInfo"`
}

func (c *chromeStream) attached(event string) {
	var t tab
	if json.Unmarshal([]byte(event), &t) == nil {
		c.mu.Lock()
		c.frames[t.Session] = t.Target.ID
		c.mu.Unlock()
	}
}

func (c *chromeStream) detached(event string) {
	var t tab
	if json.Unmarshal([]byte(event), &t) == nil {
		c.mu.Lock()
		delete(c.frames, t.Session)
		c.mu.Unlock()
	}
}

// ask uses the DevTools protocol and waits.
func ask(view *webview.View, session, method string, asked map[string]any, answer any) error {
	data, err := json.Marshal(asked)
	if err != nil {
		return err
	}
	type reply struct {
		result string
		err    error
	}
	got := make(chan reply, 1)
	view.Call(session, method, string(data), func(result string, err error) { got <- reply{result, err} })
	select {
	case r := <-got:
		if r.err != nil {
			return fmt.Errorf("%s: %w", method, r.err)
		}
		if answer == nil {
			return nil
		}
		return json.Unmarshal([]byte(r.result), answer)
	case <-time.After(answerTime):
		return fmt.Errorf("%s: %w", method, os.ErrDeadlineExceeded)
	}
}

// click presses as a real mouse, whose pointer stays where it is.
func (c *chromeStream) click(x, y float64) error {
	view, area := c.shown(), c.window.area()
	if view == nil {
		return errors.New("no page to click")
	}
	return press(view, x*float64(area.Right), y*float64(area.Bottom))
}

func press(view *webview.View, x, y float64) error {
	for _, kind := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
		event := map[string]any{"type": kind, "x": x, "y": y}
		if kind != "mouseMoved" {
			event["button"], event["clickCount"] = "left", 1
		}
		if err := ask(view, "", "Input.dispatchMouseEvent", event, nil); err != nil {
			return err
		}
	}
	return nil
}

// findConfirm tells where the middle of the button is in the page of Twitch, or nothing.
const findConfirm = `(names => {
  for (const button of document.querySelectorAll("button, [role=button], a")) {
    const name = (button.getAttribute("aria-label") || button.textContent || "").trim();
    const { left, top, width, height } = button.getBoundingClientRect();
    if (names.includes(name) && width > 0 && height > 0) return { x: left + width / 2, y: top + height / 2 };
  }
  return null;
})`

// confirm looks in the frame of Twitch, which fills the page: a place in one is the same
// in the other.
func (c *chromeStream) confirm() (bool, error) {
	c.mu.Lock()
	view := c.view
	frames := make(map[string]string, len(c.frames))
	for session, frame := range c.frames {
		frames[session] = frame
	}
	c.mu.Unlock()
	if view == nil {
		return false, nil
	}
	names, err := json.Marshal(confirmNames)
	if err != nil {
		return false, err
	}
	var errs []error
	for session, frame := range frames {
		var world struct {
			ID int64 `json:"executionContextId"`
		}
		var found struct {
			Result struct {
				Value *struct{ X, Y float64 } `json:"value"`
			} `json:"result"`
		}
		err := ask(view, session, "Page.createIsolatedWorld", map[string]any{"frameId": frame, "worldName": confirmWorld}, &world)
		if err == nil {
			err = ask(view, session, "Runtime.evaluate", map[string]any{
				"expression": findConfirm + "(" + string(names) + ")", "contextId": world.ID, "returnByValue": true,
			}, &found)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		area := c.window.area()
		if at := found.Result.Value; at != nil && at.X >= 0 && at.Y >= 0 && at.X <= float64(area.Right) && at.Y <= float64(area.Bottom) {
			return true, press(view, at.X, at.Y)
		}
	}
	return false, errors.Join(errs...)
}
