// Command tivilauncher-video plays the video files of the PC, full screen or as a small
// picture, with mpv. It is separate from the launcher, which it cannot slow down or take
// down with it. See docs/video.md. It must not be elevated.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/frontend"
	"tivilauncher/internal/extras"
	"tivilauncher/internal/folders"
	"tivilauncher/internal/hints"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/mpv"
	"tivilauncher/internal/rawinput"
	"tivilauncher/internal/video"
)

const (
	logBytes   = 1 << 20
	logBackups = 1
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-video:", err)
		os.Exit(1)
	}
}

func run() error {
	r, err := parse(os.Args[1:])
	if err != nil {
		return err
	}
	dataDir := r.data
	if dataDir == "" {
		local, err := folders.Data()
		if err != nil {
			return err
		}
		dataDir = filepath.Join(local, "TiviLauncher")
	}
	file, err := logfile.Open(filepath.Join(dataDir, "logs", "video.log"), logBytes, logBackups)
	if err != nil {
		return err
	}
	defer file.Close()
	log := slog.New(slog.NewJSONHandler(file, &slog.HandlerOptions{Level: slog.LevelWarn}))

	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		return err
	}
	p := newPlayer(log, video.OpenPlaces(filepath.Join(dataDir, video.ResumeFile)),
		filepath.Join(dataDir, video.PlayingFile), filepath.Join(dataDir, video.SettingsFile))
	s := &server{files: http.FileServerFS(dist), log: log, player: p, keys: hints.NewKeys(r.device == hints.Keyboard)}
	instance := "tivilauncher-video"
	if r.windowed {
		instance += "-windowed"
	}
	playing, stop := context.WithCancel(context.Background())
	var player sync.WaitGroup
	app := application.New(application.Options{
		Name:      "TiviLauncher Video",
		Logger:    log,
		Transport: noTransport{},
		// The launcher starts the program again to give an order: this instance does it.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               instance,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) { p.receive(data.Args) },
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(dataDir, "webview-video"),
			// Keeps the menus drawn while something covers them.
			DisabledFeatures: []string{"CalculateNativeWinOcclusion"},
		},
		OnShutdown: func() { // while mpv still has its window
			stop()
			player.Wait()
		},
	})
	if err := s.listen(); err != nil {
		return err
	}
	view := newScreen(app, log, r.windowed, func(role string) string {
		query := url.Values{"role": {role}, "language": {r.language}, "theme": {r.theme}, "highlight": {r.highlight}, "scale": {strconv.Itoa(r.scale)}}
		if r.device != "" {
			query.Set("device", r.device)
		}
		return s.address(query)
	})
	s.close, s.focus, s.leave, p.tell = app.Quit, view.focus, video.AskToLeave, video.TellPlaying
	if r.windowed { // a launcher that runs has nothing to do with this one
		s.leave = func() error { return errors.New("in development") }
		p.tell = s.leave
	}
	// The other windows belong to this one: both it and Wails must be ready for them.
	var once sync.Once
	ready := make(chan struct{})
	view.host.OnWindowEvent(pageLoaded, func(*application.WindowEvent) {
		once.Do(func() { close(ready) })
	})
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		<-ready
		picture, err := view.open()
		if err != nil {
			log.Error("no window for the picture", "error", err)
			app.Quit()
			return
		}
		p.start = func(told func(mpv.Event)) (engine, error) {
			var silent []string
			if r.windowed {
				silent = []string{"--ao=null", "--media-controls=no"}
			}
			return mpv.Start(extras.EnginePath(filepath.Join(dataDir, "mpv")), picture, told, silent...)
		}
		player.Go(func() { p.run(playing) })
		p.post(func() { p.do(r.Order) })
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
func (p *player) receive(args []string) {
	if len(args) == 0 {
		return
	}
	r, err := parse(args[1:])
	if err != nil {
		p.log.Warn("order not understood") // the error may name the file
		return
	}
	p.post(func() { p.do(r.Order) })
}

// noTransport cuts the channel through which Wails lets pages call Go, its own
// clipboard and browser functions included.
type noTransport struct{}

func (noTransport) Start(context.Context, *application.MessageProcessor) error { return nil }
func (noTransport) JSClient() []byte                                           { return nil }
func (noTransport) Stop() error                                                { return nil }
