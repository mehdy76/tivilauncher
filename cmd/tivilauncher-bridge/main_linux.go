package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/evdev"
	"tivilauncher/internal/folders"
)

const (
	usage = `Usage:
  tivilauncher-bridge [flags]            run the bridge
  tivilauncher-bridge status             show what is running, and whether the remote is there

The package installs and starts it. It needs no root, but the udev rules of the package.

Flags:
`

	configName = "bridge.json"
	configHelp = "configuration file (default: " + configName + " in ~/.config/TiviLauncher, else in /etc/tivilauncher, if any)"
)

var (
	stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

	errRunning = errors.New("another bridge is already running")
)

func exitCode(error) int { return 1 }

func dispatch(args []string) error {
	if len(args) > 0 && args[0] == "status" {
		if len(args) > 1 {
			return errors.New("status takes no argument")
		}
		return status(os.Stdout, evdev.Dir)
	}
	return run(args)
}

func platformFlags(*flag.FlagSet, *runFlags) {}

// configPaths starts with the one of the user: unlike on Windows, the bridge has no more
// rights than the programs that could change it.
func configPaths() ([]string, error) {
	dir, err := folders.Config()
	return []string{filepath.Join(dir, "TiviLauncher", configName), filepath.Join("/etc/tivilauncher", configName)}, err
}

// isPermanent is false for every error: udev gives the rights a moment after the login.
func isPermanent(error) bool { return false }

// recoverUpdate has nothing to do: the package system finishes what was interrupted.
func recoverUpdate(*slog.Logger) bool { return false }

func status(out io.Writer, dir string) error {
	yesNo := map[bool]string{true: "yes", false: "no"}
	fmt.Fprintln(out, "bridge started   ", yesNo[bridgestate.Held(bridgestate.Instance)])
	fmt.Fprintln(out, "bridge ready     ", yesNo[bridgestate.Held(bridgestate.Ready)])
	paths, err := filepath.Glob(filepath.Join(dir, "event*"))
	if err != nil {
		return err
	}
	remote, refused := "not connected", 0
	for _, path := range paths {
		d, err := evdev.Open(path)
		if err != nil {
			refused++
			continue
		}
		if isRemote(d.Info) {
			remote = path
		}
		d.Close()
	}
	fmt.Fprintln(out, "remote           ", remote)
	fmt.Fprintf(out, "devices readable  %d of %d\n", len(paths)-refused, len(paths))
	return nil
}
