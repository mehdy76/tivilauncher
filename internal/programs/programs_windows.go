// Package programs says where TiviLauncher is installed and what its programs are
// called.
package programs

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// A name ending in "w" is the same program built without a console, which would
// otherwise show up on the TV.
const (
	Bridge           = "tivilauncher-bridge.exe"
	BridgeWindowless = "tivilauncher-bridgew.exe"
	Launcher         = "tivilauncher.exe"
	TwitchPlayer     = "tivilauncher-twitch.exe"
	Browser          = "tivilauncher-browser.exe"
	VideoPlayer      = "tivilauncher-video.exe"
	Miracast         = "tivilauncher-miracast.exe"
	Shell            = "tivilauncher-shell.exe"
	ShellWindowless  = "tivilauncher-shellw.exe"
	Updater          = "tivilauncher-update.exe"
	Config           = "tivilauncher-config.exe"
)

// PhonePort is where the launcher listens to phones. It never changes: an
// installed page keeps its address.
const PhonePort = 8443

// All lists every installed program.
var All = []string{Bridge, BridgeWindowless, Launcher, TwitchPlayer, Browser, VideoPlayer, Miracast, Shell, ShellWindowless, Updater, Config}

// Dir returns the installation directory. It does not trust environment
// variables, which any program of the user could have changed.
func Dir() (string, error) { return knownFolder(windows.FOLDERID_ProgramFiles) }

// SharedDir returns a directory where every account can write.
func SharedDir() (string, error) { return knownFolder(windows.FOLDERID_ProgramData) }

func knownFolder(id *windows.KNOWNFOLDERID) (string, error) {
	parent, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, "TiviLauncher"), nil
}
