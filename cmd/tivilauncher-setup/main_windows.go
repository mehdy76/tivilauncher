// Command tivilauncher-setup installs TiviLauncher from a window. It holds all
// the programs. The window is not elevated: the program runs itself again as
// administrator, without a window, for the installation alone.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	_ "dllguard" // before anything loads a DLL

	"github.com/wailsapp/wails/v3/pkg/application"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/desktop"
	"tivilauncher/internal/elevate"
	"tivilauncher/internal/etw"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/power"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/update"
)

const (
	logName    = "setup.log"
	logBytes   = 1 << 18
	logBackups = 1
)

// payload holds programs.zip, which build.ps1 creates.
//
//go:embed all:payload
var payload embed.FS

func main() {
	install := flag.Bool("install", false, "install without a window, as administrator")
	user := flag.String("user", "", "with --install, account of the TV (default: the current one)")
	flag.Parse()
	if *install {
		err := installPrograms(*user)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tivilauncher-setup:", err)
		}
		os.Exit(setup.ExitCode(err))
	}
	s := &Setup{}
	if err := desktop.Run(desktop.Window{
		Title: "TiviLauncher", Page: "/setup.html", Width: 860, Height: 640,
		Service: application.NewService(s),
		Ready:   func(w *application.WebviewWindow) { s.window = w },
	}); err != nil {
		os.Exit(1)
	}
}

func installPrograms(user string) (err error) {
	archive, err := payload.ReadFile("payload/programs.zip")
	if err != nil {
		return errors.New("this program was built without its content: use build.ps1")
	}
	files, err := update.Unpack(archive)
	if err != nil {
		return err
	}
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	file, err := logfile.Open(filepath.Join(dir, setup.LogDir, logName), logBytes, logBackups)
	if err != nil {
		return err
	}
	defer file.Close()
	log := slog.New(slog.NewJSONHandler(file, nil))
	log.Info("installing", "version", update.Version)
	err = setup.Install(setup.Options{
		Files: files, Version: update.Version, User: user, EnableTracing: true,
		SessionName: bridgestate.TraceSession,
		Started:     func() bool { return bridgestate.Held(bridgestate.Instance) },
		Ready:       func() bool { return bridgestate.Held(bridgestate.Ready) },
		Out:         file,
	})
	if err != nil && !errors.Is(err, setup.ErrRestart) {
		log.Error("not installed", "error", err)
		return err
	}
	log.Info("installed", "restart", err != nil)
	if bridgestate.Held(shell.Instance) {
		// The supervisor starts the new one.
		if err := setup.StopLauncher(dir); err != nil {
			log.Warn("the previous launcher still runs", "error", err)
		}
	}
	return err
}

// Setup is what the page can do.
type Setup struct {
	window *application.WebviewWindow
}

// State describes the PC before the installation.
type State struct {
	Version       string `json:"version"`
	Installed     bool   `json:"installed"`
	OldVersion    bool   `json:"oldVersion"`    // under the former name
	Tracing       bool   `json:"tracing"`       // the Bluetooth trace is on already
	Administrator bool   `json:"administrator"` // the current account is one
}

// State returns it.
func (*Setup) State() State {
	administrator, err := shell.IsAdministrator()
	return State{
		Version: update.Version, Installed: installed(), OldVersion: setup.OldVersion(),
		Tracing: etw.CheckBluetoothTracing() == nil, Administrator: administrator || err != nil,
	}
}

func installed() bool {
	dir, err := programs.Dir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, programs.Launcher))
	return err == nil
}

// Results of Install.
const (
	resultDone    = "done"
	resultRestart = "restart"
	resultRefused = "refused"
	resultOld     = "old"
	resultBridge  = "bridge"
	resultByHand  = "by-hand"
	resultAccount = "account"
	resultFailed  = "failed"
)

// Install asks for the administrator rights and installs the programs.
func (s *Setup) Install() string {
	exe, err := os.Executable()
	if err != nil {
		return resultFailed
	}
	// Named, because another administrator may answer.
	user, err := setup.CurrentUser()
	if err != nil {
		return resultFailed
	}
	code, err := elevate.Run(uintptr(s.window.NativeWindow()), exe, "--install", "--user", user)
	if errors.Is(err, elevate.ErrRefused) {
		return resultRefused
	}
	if err != nil {
		return resultFailed
	}
	err = setup.Reason(code)
	for reason, result := range map[error]string{
		nil: resultDone, setup.ErrRestart: resultRestart, setup.ErrOldVersion: resultOld,
		setup.ErrBridge: resultBridge, setup.ErrByHand: resultByHand, setup.ErrOtherAccount: resultAccount,
	} {
		if err == reason { //nolint:errorlint // Reason returns them as they are
			return result
		}
	}
	return resultFailed
}

// Configure opens the settings and closes this window.
func (*Setup) Configure() error {
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	if err := exec.Command(filepath.Join(dir, programs.Config)).Start(); err != nil {
		return err
	}
	application.Get().Quit()
	return nil
}

// Restart restarts Windows.
func (*Setup) Restart() error { return power.Restart() }

// Close closes the window.
func (*Setup) Close() { application.Get().Quit() }
