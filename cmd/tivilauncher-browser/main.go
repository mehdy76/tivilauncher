// Command tivilauncher-browser shows sites of the web on the TV, with the remote as the
// only device. It is separate from the launcher so that pages never share a program with
// Go services: they have no way to speak to this one either. It must not be elevated.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/frontend"
	"tivilauncher/internal/browser"
	"tivilauncher/internal/folders"
	"tivilauncher/internal/gamepad"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/rawinput"
)

const (
	logBytes   = 1 << 20
	logBackups = 1
)

var phonePort = strconv.Itoa(programs.PhonePort)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-browser:", err)
		os.Exit(1)
	}
}

func run() error {
	r, err := parse(os.Args[1:])
	if err != nil {
		return err
	}
	local, err := folders.Data()
	if err != nil {
		return err
	}
	dataDir := filepath.Join(local, "TiviLauncher")
	file, err := logfile.Open(filepath.Join(dataDir, "logs", "browser.log"), logBytes, logBackups)
	if err != nil {
		return err
	}
	defer file.Close()
	level := slog.LevelWarn
	if r.windowed {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewJSONHandler(file, &slog.HandlerOptions{Level: level}))

	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		return err
	}
	script, err := fs.ReadFile(dist, "page.js")
	if err != nil {
		return err
	}
	if program, err := os.Executable(); err == nil && r.extension == "" {
		r.extension = browser.CookieExtension(filepath.Dir(program))
	}
	d := newDriver(r, dataDir, log)
	d.overlay = newOverlay(http.FileServerFS(dist), func(o order) { d.post(func() { d.chosen(o) }) })
	instance := "tivilauncher-browser"
	if r.windowed {
		instance += "-windowed"
	}
	app := application.New(application.Options{
		Name:      "TiviLauncher Browser",
		Logger:    log,
		Transport: noTransport{},
		// For the window over the site only. The site itself is not shown by Wails.
		Assets: application.AssetOptions{Handler: pages(d), DisableLogging: true},
		// The launcher starts the program again to open another site.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instance,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				d.receive(data.Args)
			},
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(dataDir, "webview-browser-menu"),
		},
	})
	s := newScreen(app, d, filepath.Join(dataDir, "webview-browser"))
	d.page = s
	d.tools = newDevtools(string(script), s.send)
	pads, stop := context.WithCancel(context.Background())
	defer stop()
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go d.run()
		s.watchPads(pads)
		s.watchKeys(pads)
	})
	return errors.Join(app.Run(), s.failure)
}

// receive takes the command line of another instance, whose first word is the program.
func (d *driver) receive(args []string) {
	if len(args) == 0 {
		return
	}
	r, err := parse(args[1:])
	if err != nil {
		d.log.Warn("order not understood", "error", err)
		return
	}
	d.post(func() {
		d.request.search = r.search
		d.show(scene{})
		d.page.Navigate(r.url)
	})
}

// watchKeys follows whether the keys come from a keyboard or from the remote.
func (s *screen) watchKeys(ctx context.Context) {
	last := deviceRemote
	listener, err := rawinput.WatchOrigins(func(origin rawinput.Origin) {
		device := deviceRemote
		if origin == rawinput.Typed {
			device = deviceKeyboard
		}
		if device != last {
			last = device
			s.driver.post(func() { s.driver.keysFrom(device) })
		}
	})
	if err != nil {
		s.driver.log.Warn("the hints will not follow the keyboard", "error", err)
		return
	}
	context.AfterFunc(ctx, func() { _ = listener.Stop() })
}

// watchPads lets controllers drive the browser, as the remote does.
func (s *screen) watchPads(ctx context.Context) {
	_, err := gamepad.Watch(ctx, func(e gamepad.Event) {
		if e.Button != gamepad.None && (e.Kind == gamepad.Release || s.inFront()) {
			s.driver.post(func() { s.driver.controller(e) })
		}
	})
	if err != nil {
		s.driver.log.Warn("controllers will not work", "error", err)
	}
}

// noTransport cuts the channel through which Wails lets pages call Go, its own
// clipboard and browser functions included.
type noTransport struct{}

func (noTransport) Start(context.Context, *application.MessageProcessor) error { return nil }
func (noTransport) JSClient() []byte                                           { return nil }
func (noTransport) Stop() error                                                { return nil }
