// Command tivilauncher-twitch plays Twitch channels, up to four at once, a video or a
// clip, full screen, in the official player. It is separate from the launcher so that
// web content from Twitch never shares a program with Go services. It must not be
// elevated.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/frontend"
	"tivilauncher/internal/hints"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/rawinput"
	"tivilauncher/internal/twitch"
)

const (
	logBytes   = 1 << 20
	logBackups = 1
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-twitch:", err)
		os.Exit(1)
	}
}

func run() error {
	r, err := parse(os.Args[1:])
	if err != nil {
		return err
	}
	local, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return err
	}
	dataDir := filepath.Join(local, "TiviLauncher")
	file, err := logfile.Open(filepath.Join(dataDir, "logs", "twitch.log"), logBytes, logBackups)
	if err != nil {
		return err
	}
	defer file.Close()
	log := slog.New(slog.NewJSONHandler(file, &slog.HandlerOptions{Level: slog.LevelWarn}))

	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		return err
	}
	s := &server{
		files: http.FileServerFS(dist), log: log, orders: make(chan order, 8), keys: hints.NewKeys(r.device == hints.Keyboard),
		settings: filepath.Join(dataDir, "twitch-player.json"), lives: filepath.Join(dataDir, twitch.LivesFile),
		others: filepath.Join(dataDir, twitch.OthersFile), playing: filepath.Join(dataDir, twitch.PlayingFile),
	}
	instance := "tivilauncher-twitch"
	if r.windowed {
		instance += "-windowed"
	}
	webview := filepath.Join(dataDir, "webview-twitch")
	app := application.New(application.Options{
		Name:      "TiviLauncher Twitch",
		Logger:    log,
		Transport: noTransport{},
		// The launcher starts the program again to play something else: this instance
		// does it, without losing what it plays.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instance,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				s.receive(data.Args)
			},
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: webview,
			// Nobody should have to click "play".
			AdditionalBrowserArgs: []string{"--autoplay-policy=no-user-gesture-required", cacheArgument()},
			// Keeps the video drawn while something covers it.
			DisabledFeatures: []string{"CalculateNativeWinOcclusion"},
		},
	})
	// Not before: a second instance has ended by now, and no page is open yet.
	clean, err := trimCache(webview, cacheLimit)
	if err != nil {
		log.Warn("cache not made smaller", "error", err)
	}
	go func() {
		if err := clean(); err != nil {
			log.Warn("old cache not deleted", "error", err)
		}
	}()
	if err := s.listen(); err != nil {
		return err
	}
	view := newScreen(app, log, r.windowed, func(role string, more url.Values) string {
		query := url.Values{"role": {role}, "language": {r.language}, "theme": {r.theme}, "highlight": {r.highlight}, "scale": {strconv.Itoa(r.scale)}}
		if r.windowed {
			query.Set("silent", "true")
		}
		if r.device != "" {
			query.Set("device", r.device)
		}
		maps.Copy(query, more)
		return s.address(query)
	})
	s.close, s.focus, s.click, s.confirm, s.arrange = app.Quit, view.focus, view.click, view.confirm, view.arrange
	view.rest = s.rest
	s.add, s.leave, s.told = twitch.AskToAdd, twitch.AskToLeave, twitch.TellStreams
	if r.windowed { // a launcher that runs has nothing to do with this one
		s.add = func() error { return errors.New("in development") }
		s.leave, s.told = s.add, s.add
	}
	// The other windows belong to this one: both it and Wails must be ready for them.
	var once sync.Once
	ready := make(chan struct{})
	view.host.OnWindowEvent(events.Windows.WebViewNavigationCompleted, func(*application.WindowEvent) {
		once.Do(func() { close(ready) })
	})
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		<-ready
		_ = os.Remove(s.playing) // what played the last time
		view.open(url.Values{r.Kind: {r.Value}, "chat": {strconv.FormatBool(r.chat)}})
	})
	listener, err := rawinput.WatchOrigins(func(origin rawinput.Origin) { s.keys.Set(origin == rawinput.Typed) })
	if err != nil {
		log.Warn("the hints will not follow the keyboard", "error", err)
	} else {
		defer func() { _ = listener.Stop() }()
	}
	return app.Run()
}

// receive takes the command line of another instance, whose first word is the program.
func (s *server) receive(args []string) {
	if len(args) == 0 {
		return
	}
	r, err := parse(args[1:])
	if err != nil {
		s.log.Warn("order not understood", "error", err)
		return
	}
	select {
	case s.orders <- r.order:
	default: // the page is gone
		s.log.Warn("too many orders")
	}
}

// rest tells the page to pause all the streams, or to go on.
func (s *server) rest(yes bool) bool {
	o := order{Do: "wake"}
	if yes {
		o.Do = "rest"
	}
	select {
	case s.orders <- o:
		return true
	default:
		return false
	}
}

// noTransport cuts the channel through which Wails lets pages call Go, its own
// clipboard and browser functions included.
type noTransport struct{}

func (noTransport) Start(context.Context, *application.MessageProcessor) error { return nil }
func (noTransport) JSClient() []byte                                           { return nil }
func (noTransport) Stop() error                                                { return nil }
