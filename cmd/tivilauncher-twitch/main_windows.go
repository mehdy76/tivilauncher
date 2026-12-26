// Command tivilauncher-twitch plays one Twitch channel, full screen, in the official
// player. It is separate from the launcher so that web content from Twitch never
// shares a program with Go services. It must not be elevated.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/frontend"
	"tivilauncher/internal/apps"
	"tivilauncher/internal/logfile"
)

const (
	logBytes   = 1 << 20
	logBackups = 1
)

var channelPattern = regexp.MustCompile(`^[a-z0-9_]{1,25}$`)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-twitch:", err)
		os.Exit(1)
	}
}

func run() error {
	channel := flag.String("channel", "", "channel to play")
	language := flag.String("language", "fr", "language of the messages")
	theme := flag.String("theme", "velvet", "theme of the messages")
	chat := flag.Bool("chat", false, "show the chat")
	flag.Parse()
	if !channelPattern.MatchString(*channel) {
		return errors.New("--channel: expected a channel name in lower case")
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
	app := application.New(application.Options{
		Name:      "TiviLauncher Twitch",
		Logger:    log,
		Transport: noTransport{},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(dataDir, "webview-twitch"),
			// There is no mouse to click "play" with.
			AdditionalBrowserArgs: []string{"--autoplay-policy=no-user-gesture-required"},
		},
	})
	address, err := serve(dist, url.Values{
		"channel": {*channel}, "language": {*language}, "theme": {*theme}, "chat": {strconv.FormatBool(*chat)},
	}, app.Quit)
	if err != nil {
		return err
	}
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:                       "player",
		Title:                      "Twitch",
		URL:                        address,
		Width:                      1280,
		Height:                     720,
		Frameless:                  true,
		StartState:                 application.WindowStateFullscreen,
		BackgroundColour:           application.NewRGB(0, 0, 0),
		DefaultContextMenuDisabled: true,
	})
	cover := func(*application.WindowEvent) {
		if err := apps.Cover(uintptr(window.NativeWindow())); err != nil {
			log.Warn("player does not fill the screen", "error", err)
		}
	}
	window.OnWindowEvent(events.Common.WindowShow, cover)
	// Wails moves the window once more after showing it.
	window.OnWindowEvent(events.Windows.WebViewNavigationCompleted, cover)
	return app.Run()
}

// noTransport cuts the channel through which Wails lets pages call Go, its own
// clipboard and browser functions included.
type noTransport struct{}

func (noTransport) Start(context.Context, *application.MessageProcessor) error { return nil }
func (noTransport) JSClient() []byte                                           { return nil }
func (noTransport) Stop() error                                                { return nil }
