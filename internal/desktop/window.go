// Package desktop shows the windows meant for a mouse and a keyboard, unlike the
// home screen.
package desktop

import (
	"io/fs"
	"log/slog"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tivilauncher/frontend"
	"tivilauncher/internal/folders"
)

// Window describes the only window of a program.
type Window struct {
	Title         string
	Page          string // of the frontend
	Width, Height int
	Service       application.Service              // whose methods the page calls
	Ready         func(*application.WebviewWindow) // called before the window shows
}

// Run shows the window until it is closed.
func Run(w Window) error {
	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		return err
	}
	local, err := folders.Data()
	if err != nil {
		return err
	}
	app := application.New(application.Options{
		Name:     w.Title,
		Logger:   slog.New(slog.DiscardHandler),
		Services: []application.Service{w.Service},
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(dist)},
		// Not the one of the launcher, which may be running.
		Windows: application.WindowsOptions{WebviewUserDataPath: filepath.Join(local, "TiviLauncher", "webview-desktop")},
	})
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: w.Title, URL: w.Page,
		Width: w.Width, Height: w.Height, MinWidth: 640, MinHeight: 480,
		BackgroundColour:           application.NewRGB(6, 4, 9),
		DefaultContextMenuDisabled: true,
	})
	w.Ready(window)
	return app.Run()
}
