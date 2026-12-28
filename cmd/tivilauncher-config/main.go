// Command tivilauncher-config changes the settings of the launcher from a window,
// with a mouse and a keyboard. It must not be elevated.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/config"
	"tivilauncher/internal/desktop"
	"tivilauncher/internal/folders"
	"tivilauncher/internal/module"
	"tivilauncher/internal/qbittorrent"
	"tivilauncher/internal/secret"
	"tivilauncher/internal/youtube"
)

const (
	instanceMutex = `Local\TiviLauncherConfig`
	windowTitle   = "Configurer TiviLauncher"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-config:", err)
		os.Exit(1)
	}
}

func run() error {
	path := flag.String("config", "", "configuration file (default: launcher.json of this account)")
	uninstall := flag.Bool("uninstall", false, "offer to uninstall TiviLauncher")
	flag.Parse()
	release, err := bridgestate.Hold(instanceMutex)
	if errors.Is(err, bridgestate.ErrHeld) {
		desktop.BringForward(windowTitle)
		return nil
	}
	if err != nil {
		return err
	}
	defer release()
	if *path == "" {
		// The launcher may never have run since the program was renamed.
		_ = config.MoveOldFiles()
		if *path, err = config.LauncherPath(); err != nil {
			return err
		}
	}
	page := "/config.html"
	if *uninstall {
		page += "?uninstall"
	}
	local, err := folders.Data()
	if err != nil {
		return err
	}
	// Where the launcher reads it.
	data := filepath.Join(local, "TiviLauncher")
	c := &Config{
		path: *path, data: data,
		google:   secret.File(filepath.Join(data, youtube.ClientFile)),
		torrents: secret.File(filepath.Join(data, module.SecretFile(qbittorrent.ID))),
	}
	err = desktop.Run(desktop.Window{
		Title: windowTitle, Page: page, Width: 1000, Height: 760,
		Service: application.NewService(c),
		Ready:   func(w *application.WebviewWindow) { c.window = w },
	})
	c.mu.Lock() // the last change may still be being written
	return err
}
