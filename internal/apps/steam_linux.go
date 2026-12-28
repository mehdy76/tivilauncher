package apps

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/config"
	"tivilauncher/internal/x11"
)

// Steam is not like the other applications: another program, steamwebhelper, draws its
// windows, Big Picture is only one of them, and steam goes on without any. What starts
// it is a script, somewhere else, in a sandbox for Flatpak and Snap.

const (
	steamProgram = "steam"
	steamHelper  = "steamwebhelper"
)

// ofSteam reports whether a program is Steam, or the one that draws its windows: both
// are in the folder where it updates itself, .../Steam/ubuntu12_32 or .../Steam/steamrt64.
func ofSteam(image string) bool {
	name := filepath.Base(image)
	return (name == steamProgram || name == steamHelper) && strings.Contains(strings.ToLower(filepath.Dir(image)), "steam")
}

// steamProcess returns the process of Steam.
func steamProcess() (p info, found bool) {
	for _, p := range processes() {
		if image := imagePath(p.pid); filepath.Base(image) == steamProgram && ofSteam(image) && !p.dead {
			return p, true
		}
	}
	return info{}, false
}

// isGame reports whether a command line is the one that Steam starts each game with:
//
//	.../reaper SteamLaunch AppId=570 -- .../dota.sh
//
// RunningAppID, in the registry.vdf of Steam, is only written from time to time.
func isGame(args []string) bool {
	return len(args) > 2 && args[1] == "SteamLaunch" && slices.ContainsFunc(args, func(arg string) bool {
		id, found := strings.CutPrefix(arg, "AppId=")
		return found && id != "" && id != "0"
	})
}

// busy reports whether Steam runs a game, which may hide Big Picture.
func (*linuxSystem) busy(app config.App) bool {
	if !app.Steam() {
		return false
	}
	return slices.ContainsFunc(processes(), func(p info) bool { return !p.dead && isGame(arguments(p.pid)) })
}

// prompt returns a window of Steam that waits for the user before Big Picture shows,
// such as the one to sign in.
func (*linuxSystem) prompt(app config.App) window {
	if !app.Steam() {
		return 0
	}
	return steamWindow(func(title string, fills bool) bool {
		return title != "" && title != steamDesktop && !isBigPicture(title, fills)
	})
}

// bigPicture returns the window of Big Picture, 0 when it does not show.
func bigPicture() window { return steamWindow(isBigPicture) }

func steamWindow(wanted func(title string, fills bool) bool) window {
	c, err := x11.Shared()
	if err != nil {
		return 0
	}
	for _, w := range c.Stacked() {
		if isMainWindow(c, w) && ofSteam(imagePath(c.PID(w))) && wanted(c.Title(w), fillsScreen(c, w)) {
			return window(w)
		}
	}
	return 0
}

func fillsScreen(c *x11.Conn, w xproto.Window) bool {
	screen, err := c.Screen(w)
	if err != nil {
		return false
	}
	r, err := c.Rect(w)
	return err == nil && near(r, screen)
}

// stopSteam asks Steam to exit. Closing Big Picture would leave its usual window.
func stopSteam(app config.App) {
	if _, runs := steamProcess(); !runs {
		return // this would start it
	}
	command := exec.Command(exePath(app), "-shutdown")
	if command.Start() == nil {
		go func() { _ = command.Wait() }()
	}
}
