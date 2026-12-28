// Command tivilauncher-shell replaces the Windows desktop of an account with the
// launcher, and keeps the launcher running there. It must not be elevated. On Linux it
// is the program of the session "TiviLauncher".
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/config"
	"tivilauncher/internal/folders"
	"tivilauncher/internal/hotkey"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/remote"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/update"
	"tivilauncher/internal/volume"
)

const (
	logBytes      = 1 << 20
	logBackups    = 3
	updateTimeout = 3 * time.Minute
)

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-shell:", err)
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	if len(args) == 1 {
		switch args[0] {
		case "install":
			return shell.Install(os.Stdout)
		case "uninstall":
			return shell.Uninstall(os.Stdout)
		case "status":
			return shell.Status(os.Stdout, bridgestate.Held(shell.Instance))
		case update.CheckCommand:
			return nil
		case "run":
			return run()
		}
	}
	if done, err := dispatchSystem(args); done {
		return err
	}
	fmt.Fprint(os.Stderr, usage)
	return errors.New("expected one command")
}

// run must end with something on screen, whatever fails.
func run() error {
	release, err := bridgestate.Hold(shell.Instance)
	if errors.Is(err, bridgestate.ErrHeld) {
		return errors.New("already running")
	}
	if err != nil {
		return errors.Join(err, shell.StartDesktop())
	}
	defer release()

	moveError := config.MoveOldFiles() // before anything reads or writes there
	log, closeLog := openLog()
	defer closeLog()
	if moveError != nil {
		log.Error("the settings of TvShell, the former name, were not all moved", "error", moveError)
	}
	exe, err := os.Executable()
	if err != nil {
		log.Error("cannot find the launcher", "error", err)
		return shell.StartDesktop()
	}
	log.Info("shell running")

	group, err := newFamily(log, filepath.Dir(exe))
	if err != nil {
		log.Warn("the launcher may outlive this program", "error", err)
	}
	stop := func() {}
	if !shell.HasDesktop() {
		go startPrograms(log, group) // one of them may block, on a UAC prompt for example
		stop = handleVolume(log)
	}
	path := filepath.Join(filepath.Dir(exe), programs.Launcher)
	shell.Supervise(log, func() (int, error) {
		announced := update.ReadResult(filepath.Dir(exe))
		code, err := group.launch(path)
		if code != shell.ExitDesktop && code != shell.ExitRestart && waitForUpdate(filepath.Dir(exe), announced) {
			return shell.ExitRestart, nil // to the new version, or back to the previous one
		}
		return code, err
	}, shell.SessionEnded, time.Now)
	stop() // the desktop handles the keys itself
	group.end()
	if err := shell.StartDesktop(); err != nil {
		log.Error("desktop", "error", err)
		return err
	}
	log.Info("desktop running")
	return nil
}

// waitForUpdate reports whether an installation was going on. A new version that
// does not start is about to be replaced: trying it again is of no use. But one
// announced since the launcher started has yet to be tried, even if it failed before.
func waitForUpdate(dir string, announced update.Result) bool {
	if !bridgestate.Held(update.Installing) {
		return false
	}
	for deadline := time.Now().Add(updateTimeout); bridgestate.Held(update.Installing) && time.Now().Before(deadline); {
		if result := update.ReadResult(dir); result.Error == "" && result != announced {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return true
}

// openLog falls back to no log: it must not prevent the TV from starting.
func openLog() (*slog.Logger, func()) {
	local, err := folders.Data()
	if err != nil {
		return slog.New(slog.DiscardHandler), func() {}
	}
	file, err := logfile.Open(filepath.Join(local, "TiviLauncher", "logs", "shell.log"), logBytes, logBackups)
	if err != nil {
		return slog.New(slog.DiscardHandler), func() {}
	}
	return slog.New(slog.NewJSONHandler(file, nil)), func() { _ = file.Close() }
}

// startPrograms stands in for the desktop, which starts the "Run" registry keys
// and the Startup folder, or the autostart folders on Linux: only the programs listed in
// the configuration start.
func startPrograms(log *slog.Logger, group *family) {
	path, err := config.LauncherPath()
	if err != nil {
		log.Error("no startup programs", "error", err)
		return
	}
	cfg, err := config.LoadLauncher(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Error("no startup programs", "error", err)
		}
		return
	}
	for _, program := range cfg.Startup {
		if err := group.startProgram(program); err != nil {
			log.Error("cannot start program", "exe", program.Exe, "error", err)
			continue
		}
		log.Info("program started", "exe", program.Exe)
	}
}

func handleVolume(log *slog.Logger) (stop func()) {
	keys := []uint32{uint32(remote.KeyVolumeUp), uint32(remote.KeyVolumeDown)}
	stop, err := hotkey.Listen(keys, hotkey.Repeat, func(key uint32) {
		if err := volume.Step(key == uint32(remote.KeyVolumeUp)); err != nil {
			log.Warn("volume", "error", err)
		}
	})
	if err != nil {
		log.Error("the volume buttons will not work", "error", err)
		return func() {}
	}
	return stop
}
