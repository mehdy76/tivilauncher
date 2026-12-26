// Command tivilauncher-shell replaces the Windows desktop of an account with the
// launcher, and keeps the launcher running there. It must not be elevated.
package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/config"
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

const usage = `Usage, from the TV account and without elevation:
  tivilauncher-shell install    start this account on TiviLauncher instead of the desktop
  tivilauncher-shell uninstall  give this account its desktop back
  tivilauncher-shell status     show what this account starts on
  tivilauncher-shell run        what Windows starts: the launcher, supervised
`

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

	stop := func() {}
	if !shell.HasDesktop() {
		go startPrograms(log) // one of them may block, on a UAC prompt for example
		stop = handleVolume(log)
	}
	job, err := newJob()
	if err != nil {
		log.Warn("the launcher may outlive this program", "error", err)
	}
	path := filepath.Join(filepath.Dir(exe), programs.Launcher)
	shell.Supervise(log, func() (int, error) {
		announced := update.ReadResult(filepath.Dir(exe)).Version
		code, err := launch(path, job)
		if code != shell.ExitDesktop && code != shell.ExitRestart && waitForUpdate(filepath.Dir(exe), announced) {
			return shell.ExitRestart, nil // to the new version, or back to the previous one
		}
		return code, err
	}, shell.SessionEnded, time.Now)
	stop() // the desktop handles the keys itself
	if err := shell.StartDesktop(); err != nil {
		log.Error("desktop", "error", err)
		return err
	}
	log.Info("desktop running")
	return nil
}

// waitForUpdate reports whether an installation was going on. A new version that
// does not start is about to be replaced: trying it again is of no use. But one
// announced since the launcher started has yet to be tried.
func waitForUpdate(dir, announced string) bool {
	if !bridgestate.Held(update.Installing) {
		return false
	}
	for deadline := time.Now().Add(updateTimeout); bridgestate.Held(update.Installing) && time.Now().Before(deadline); {
		if result := update.ReadResult(dir); result.Error == "" && result.Version != announced {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return true
}

// openLog falls back to no log: it must not prevent the TV from starting.
func openLog() (*slog.Logger, func()) {
	local, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return slog.New(slog.DiscardHandler), func() {}
	}
	file, err := logfile.Open(filepath.Join(local, "TiviLauncher", "logs", "shell.log"), logBytes, logBackups)
	if err != nil {
		return slog.New(slog.DiscardHandler), func() {}
	}
	return slog.New(slog.NewJSONHandler(file, nil)), func() { _ = file.Close() }
}

// newJob ends the launcher along with this program: restarted, it could not start
// a second one.
func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	return job, err
}

func launch(path string, job windows.Handle) (int, error) {
	cmd := exec.Command(path)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	if job != 0 {
		_ = cmd.Process.WithHandle(func(process uintptr) {
			_ = windows.AssignProcessToJobObject(job, windows.Handle(process))
		})
	}
	err := cmd.Wait()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// startPrograms stands in for the desktop, which starts the "Run" registry keys
// and the Startup folder: only the programs listed in the configuration start.
func startPrograms(log *slog.Logger) {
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
		if err := startProgram(program); err != nil {
			log.Error("cannot start program", "exe", program.Exe, "error", err)
			continue
		}
		log.Info("program started", "exe", program.Exe)
	}
}

func startProgram(program config.Program) error {
	path, err := registry.ExpandString(program.Exe)
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(filepath.Clean(path))
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(program.Args))
	if err != nil {
		return err
	}
	// Minimised, so that it does not cover the home screen.
	return windows.ShellExecute(0, nil, file, args, nil, windows.SW_SHOWMINNOACTIVE)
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
