package main

import (
	"encoding/base64"
	"errors"
	"math"
	"net/url"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/browser"
	"tivilauncher/internal/webview"
)

// comfortable is how wide a page thinks the screen is, in its own pixels: from the
// sofa, one reads text half larger than at a desk.
const comfortable = 1280

// lastWords is how long the page has to give its name and its icon.
const lastWords = 1500 * time.Millisecond

// lending is how long the page has to fill the screen after a click.
const lending = 400 * time.Millisecond

// reclaiming is the same, once it has handled the click. Meanwhile the keys of the remote
// are lost: it is shorter than the time between two presses.
const reclaiming = 120 * time.Millisecond

// chromium are the options of the browser. Names of this PC lead nowhere, whatever asks.
const chromium = `--host-resolver-rules="MAP localhost ~NOTFOUND, MAP *.localhost ~NOTFOUND, MAP 127.* ~NOTFOUND, MAP [::1] ~NOTFOUND, MAP 0.0.0.0 ~NOTFOUND"`

// noPrint removes the only function that opens a window of Windows, that the remote
// could not close.
const noPrint = `Object.defineProperty(window, "print", { value() {}, writable: true, configurable: true });`

// screen is the window, which holds the page and has the keyboard, and the one above it,
// ours, for the menus. Its methods come from the driver.
type screen struct {
	app     *application.App
	driver  *driver
	dataDir string
	host    *application.WebviewWindow

	// For the thread of the windows.
	view   *webview.View
	zoom   int // in percent
	scale  float64
	icon   *time.Timer
	lent   *time.Timer // while the page has the keyboard
	loaded string      // the address of the last page that came

	mu      sync.Mutex
	over    *application.WebviewWindow
	overlay bool // whether it shows
}

func newScreen(app *application.App, d *driver, dataDir string) *screen {
	s := &screen{app: app, driver: d, dataDir: dataDir, zoom: usualZoom, scale: 1}
	options := application.WebviewWindowOptions{
		Name: "browser", Title: "TiviLauncher Browser",
		Width: 1280, Height: 720,
		Frameless:        true,
		BackgroundColour: application.NewRGB(0, 0, 0),
		// No page of Wails: it would let the site speak to Go.
		NativeContent: &application.NativeContentOptions{Attach: s.attach, Close: s.detach},
	}
	if !d.request.windowed {
		options.StartState = application.WindowStateFullscreen
	}
	s.host = app.Window.NewWithOptions(options)
	follow := func(*application.WindowEvent) { s.lay() }
	s.host.OnWindowEvent(events.Common.WindowDidMove, follow)
	s.host.OnWindowEvent(events.Common.WindowDidResize, follow)
	s.host.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { app.Quit() })
	return s
}

func (s *screen) handle() uintptr { return uintptr(s.host.NativeWindow()) }

// inFront tells whether the user is here, rather than on another application.
func (s *screen) inFront() bool { return apps.InFront() }

// open fills the screen and adds the window over the page. The thread of the windows must
// not wait for it.
func (s *screen) open() {
	application.InvokeSync(func() {
		if !s.driver.request.windowed && !apps.Topmost(s.handle()) { // else the launcher has put it in a corner
			s.driver.warn("fill the screen", apps.Cover(s.handle()))
		}
	})
	r := s.driver.request
	query := url.Values{"language": {r.language}, "theme": {r.theme}, "highlight": {r.highlight}, "scale": {strconv.Itoa(r.scale)}, "keyboard": {r.keyboard}}
	over := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "overlay", Title: "TiviLauncher Browser", URL: "/browser.html?" + query.Encode(),
		Width: 1280, Height: 720,
		Frameless: true, ShowInactive: true,
		BackgroundType:             application.BackgroundTypeTransparent,
		BackgroundColour:           application.NewRGBA(0, 0, 0, 0),
		DefaultContextMenuDisabled: true,
		Windows:                    application.WindowsWindow{HiddenOnTaskbar: true},
	})
	handle := uintptr(over.NativeWindow())
	s.driver.warn("attach the menus", apps.Attach(handle, s.handle()))
	s.driver.warn("prepare the menus", apps.Overlay(handle))
	over.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		// Wails says so, then puts the window below all the others.
		application.InvokeSync(func() {})
		s.lay()
	})
	s.mu.Lock()
	s.over = over
	s.mu.Unlock()
	go s.followRest()
}

// attach puts the page in the window.
func (s *screen) attach(host *application.WebviewWindow) error {
	handle := uintptr(host.NativeWindow())
	if err := listen(handle, s); err != nil {
		return err
	}
	arguments := chromium
	if s.driver.request.local {
		arguments = ""
	}
	if s.driver.request.mute {
		arguments += " --mute-audio"
	}
	return s.show(webview.Options{
		Extensions: s.driver.hidesCookies(),
		Window:     handle, DataDir: s.dataDir, Arguments: arguments,
		Language: s.driver.request.language, Muted: s.driver.request.mute, Script: noPrint, Events: s.events(),
	}, time.Now().Add(leaving))
}

// leaving is how long the browser of the last time may take to go. It keeps the data
// folder meanwhile, with its own choice about extensions.
const leaving = 8 * time.Second

func (s *screen) show(options webview.Options, until time.Time) error {
	return webview.Open(options, func(view *webview.View, err error) {
		if (errors.Is(err, windows.ERROR_BUSY) || errors.Is(err, windows.ERROR_INVALID_STATE)) && time.Now().Before(until) {
			time.AfterFunc(300*time.Millisecond, func() {
				application.InvokeAsync(func() { s.driver.warn("open the page again", s.show(options, until)) })
			})
			return
		}
		if err != nil {
			s.driver.log.Error("no browser", "error", err)
			s.app.Quit()
			return
		}
		s.view = view
		s.place()
		s.driver.warn("show the page", view.Show(true))
		s.driver.warn("follow the frames", s.followFrames())
		// A window that starts full screen, without a page of Wails, never says that it shows.
		go s.open()
		s.extend(options.Extensions, func() {
			s.driver.post(func() {
				s.driver.start()
				s.driver.warn("prepare the page", s.driver.tools.prepare(""))
				s.Navigate(s.driver.request.url)
			})
		})
	})
}

// extending is how long the first page waits for the extension, which would miss it.
const extending = 3 * time.Second

// extend starts the extension, then the pages, with or without it.
func (s *screen) extend(wanted bool, then func()) {
	if !wanted {
		then()
		return
	}
	var once sync.Once
	late := time.AfterFunc(extending, func() {
		s.driver.log.Warn("the extension is late")
		once.Do(then)
	})
	began := time.Now()
	s.view.Extend(s.driver.request.extension, func(err error) {
		late.Stop()
		s.driver.warn("start the extension", err)
		s.driver.log.Debug("extension", "took", time.Since(began).String())
		once.Do(then)
	})
}

func (s *screen) detach(done func()) {
	if s.view != nil {
		s.view.Close()
		s.view = nil
	}
	done()
}

func (s *screen) followFrames() error {
	d := s.driver
	if err := s.view.On("Target.attachedToTarget", func(_, event string) {
		d.post(func() { d.warn("follow a frame", d.tools.attached(event)) })
	}); err != nil {
		return err
	}
	return s.view.On("Target.detachedFromTarget", func(_, event string) {
		d.post(func() { d.tools.detached(event) })
	})
}

func (s *screen) events() webview.Events {
	d := s.driver
	return webview.Events{
		Starting: func(address string, frame bool) bool {
			if !d.request.allowed(address, frame) {
				d.log.Info("address refused", "frame", frame)
				return false
			}
			if !frame {
				d.address.Store(address)
				d.post(func() { d.starting(address) })
			}
			return true
		},
		Completed: func(status webview.Status) {
			d.log.Debug("completed", "status", status, "address", s.view.Address())
			d.post(func() { d.completed(failure(status)) })
			if status == webview.StatusOK {
				s.remember()
			}
		},
		// Pages that change their address without another page.
		Changed: func() {
			if s.view == nil {
				return
			}
			d.address.Store(s.view.Address())
			if s.loaded != "" {
				s.remember()
			}
		},
		NewWindow: func(address string) {
			if d.request.allowed(address, false) {
				d.warn("open in place", s.view.Navigate(address))
			}
		},
		Request:    d.blocks,
		FullScreen: func(on bool) { d.post(func() { d.setFullScreen(on) }) },
		Download:   func() { d.post(func() { d.note(bar{Note: "download"}) }) },
		Menu:       func() { d.post(d.menu) },
		Close:      func() { d.post(d.back) },
		Crashed: func(gone bool) {
			if gone {
				d.log.Error("the browser has stopped")
				s.app.Quit()
				return
			}
			d.post(func() { d.completed("crashed") })
		},
		Dialog: func(kind webview.DialogKind, message, value string, answer func(bool, string)) {
			names := map[webview.DialogKind]string{webview.DialogAlert: "alert", webview.DialogConfirm: "confirm", webview.DialogPrompt: "prompt"}
			d.post(func() {
				d.question(names[kind], message, value, func(ok bool, text string) {
					application.InvokeAsync(func() { answer(ok, text) })
				})
			})
		},
		Focused: s.takeKeyboard,
	}
}

// failure names what to tell the user, "" when the page shows.
func failure(status webview.Status) string {
	switch {
	case status == webview.StatusOK, status == 0:
		return "" // a page that says no by itself is one
	case status == webview.StatusCanceled, status == webview.StatusAborted:
		return givenUp
	case status >= webview.StatusCertFirst && status <= webview.StatusCertLast:
		return "certificate"
	case status == webview.StatusOffline:
		return "offline"
	case status == webview.StatusNotFound:
		return "notFound"
	}
	return "unreachable"
}

// remember notes the page among the last ones, once it has settled.
func (s *screen) remember() {
	if s.icon != nil {
		s.icon.Stop()
	}
	s.loaded = s.view.Address()
	s.icon = time.AfterFunc(lastWords, func() {
		application.InvokeAsync(func() {
			if s.view == nil {
				return
			}
			s.view.Icon(func(png []byte) {
				image := ""
				if len(png) > 0 {
					image = browser.Image("data:image/png;base64," + base64.StdEncoding.EncodeToString(png))
				}
				s.driver.post(func() { s.driver.seen(image) })
			})
		})
	})
}

const (
	restPoll = 200 * time.Millisecond
	// restAgain is how often to pause again what starts meanwhile.
	restAgain = 2 * time.Second
)

// followRest does what the launcher tells the window, see apps.SetResting.
func (s *screen) followRest() {
	resting, asked := false, time.Time{}
	for range time.Tick(restPoll) {
		now := apps.Resting(s.handle())
		if now == resting && (!now || time.Since(asked) < restAgain) {
			continue
		}
		resting, asked = now, time.Now()
		s.driver.post(func() { s.driver.rest(now) })
	}
}

// takeKeyboard gives the keys back to the window: the page only gets those we send.
func (s *screen) takeKeyboard() {
	if s.lent == nil {
		_, _, _ = procSetFocus.Call(s.handle())
	}
}

// Lend gives the keyboard to the page for a moment: it cannot fill the screen without.
func (s *screen) Lend() {
	s.onView(func(v *webview.View) {
		if !apps.InFront() {
			return
		}
		if s.lent != nil {
			s.lent.Stop()
		}
		s.lent = time.AfterFunc(lending, func() {
			application.InvokeAsync(func() {
				s.lent = nil
				s.takeKeyboard()
			})
		})
		v.Focus()
	})
}

// Reclaim takes the keyboard back sooner.
func (s *screen) Reclaim() {
	application.InvokeAsync(func() {
		if s.lent != nil && s.lent.Stop() {
			s.lent.Reset(reclaiming)
		}
	})
}

func (s *screen) lay() {
	application.InvokeAsync(s.place)
}

// place puts the page and the menus where the window is. In a corner, the page is the
// same one, smaller.
func (s *screen) place() {
	host := s.handle()
	if host == 0 {
		return
	}
	var r windows.Rect
	_, _, _ = procGetClientRect.Call(host, uintptr(unsafe.Pointer(&r)))
	if s.view != nil && r.Right > 0 {
		s.scale = float64(r.Right) / (float64(max(96, dpi(host))) / 96) / comfortable
		s.driver.warn("place the page", s.view.Lay(r, s.scale*float64(s.zoom)/100))
		s.view.Moved()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.over == nil {
		return
	}
	over := uintptr(s.over.NativeWindow())
	if !s.overlay || !s.driver.request.windowed && apps.Small(host) {
		apps.Hide(over) // nothing to draw over a video
		return
	}
	s.driver.warn("place the menus", apps.Lay(over, host, 0, 0, 0, 1, 1))
	apps.ShowBehind(over)
}

// What the driver asks, from its goroutine.

func (s *screen) onView(f func(v *webview.View)) {
	application.InvokeSync(func() {
		if s.view != nil {
			f(s.view)
		}
	})
}

func (s *screen) send(session, method, params string, done func(string, error)) {
	application.InvokeAsync(func() {
		if s.view == nil {
			done("", errSlow)
			return
		}
		s.view.Call(session, method, params, done)
	})
}

func (s *screen) Navigate(address string) {
	s.onView(func(v *webview.View) { s.driver.warn("open", v.Navigate(address)) })
}

func (s *screen) Reload()  { s.onView((*webview.View).Reload) }
func (s *screen) Forward() { s.onView((*webview.View).Forward) }
func (s *screen) Close()   { s.app.Quit() }

func (s *screen) Back() (done bool) {
	s.onView(func(v *webview.View) {
		if done = v.CanBack(); done {
			v.Back()
		}
	})
	return done
}

func (s *screen) SetZoom(percent int) {
	application.InvokeSync(func() {
		if s.zoom != percent {
			s.zoom = percent
			s.place()
		}
	})
}

// Scale is how much larger than its own pixels the page shows.
func (s *screen) Scale() (scale float64) {
	application.InvokeSync(func() { scale = s.scale * float64(s.zoom) / 100 })
	return math.Max(scale, 0.05)
}

func (s *screen) Show(overlay bool) {
	s.mu.Lock()
	same := s.overlay == overlay
	s.overlay = overlay
	s.mu.Unlock()
	if !same {
		s.lay()
	}
}

func (s *screen) State() (title, address string, back, forward bool) {
	s.onView(func(v *webview.View) {
		title, address, back, forward = v.Title(), v.Address(), v.CanBack(), v.CanForward()
	})
	return title, address, back, forward
}
