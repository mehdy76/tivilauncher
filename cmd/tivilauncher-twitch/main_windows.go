// Command tivilauncher-twitch plays one Twitch channel, video or clip, full screen,
// in the official player. It is separate from the launcher so that web content from Twitch never
// shares a program with Go services. It must not be elevated.
package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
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

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-twitch:", err)
		os.Exit(1)
	}
}

func run() error {
	channel := flag.String("channel", "", "channel to play live")
	video := flag.String("video", "", "identifier of a video to play")
	clip := flag.String("clip", "", "identifier of a clip to play")
	language := flag.String("language", "fr", "language of the messages")
	theme := flag.String("theme", "velvet", "theme of the messages")
	chat := flag.Bool("chat", false, "show the chat")
	flag.Parse()
	page, err := media(*channel, *video, *clip)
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
	app := application.New(application.Options{
		Name:      "TiviLauncher Twitch",
		Logger:    log,
		Transport: noTransport{},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(dataDir, "webview-twitch"),
			// There is no mouse to click "play" with.
			AdditionalBrowserArgs: []string{"--autoplay-policy=no-user-gesture-required"},
			// Keeps the video drawn while something covers it.
			DisabledFeatures: []string{"CalculateNativeWinOcclusion"},
		},
	})
	page.Set("language", *language)
	page.Set("theme", *theme)
	page.Set("chat", strconv.FormatBool(*chat))
	var window *application.WebviewWindow
	address, err := serve(dist, page, app.Quit, func(x, y float64) {
		if err := click(uintptr(window.NativeWindow()), x, y); err != nil {
			log.Warn("cannot press play", "error", err)
		}
	})
	if err != nil {
		return err
	}
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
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
		if apps.Topmost(uintptr(window.NativeWindow())) {
			return // the launcher has put it in a corner
		}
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
