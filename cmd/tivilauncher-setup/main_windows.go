// Command tivilauncher-setup installs TiviLauncher from a window. It holds all
// the programs. The window is not elevated: the program runs itself again as
// administrator, without a window, for the installation alone.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"

	_ "dllguard" // before anything loads a DLL

	"github.com/wailsapp/wails/v3/pkg/application"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/assistant"
	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/config"
	"tivilauncher/internal/desktop"
	"tivilauncher/internal/elevate"
	"tivilauncher/internal/etw"
	"tivilauncher/internal/extras"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/power"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/remotefilter"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/speech"
	"tivilauncher/internal/update"
	"tivilauncher/internal/voice"
)

const (
	logName    = "setup.log"
	logBytes   = 1 << 18
	logBackups = 1
)

// payload holds programs.zip and remote-filter.zip, which build.ps1 creates.
//
//go:embed all:payload
var payload embed.FS

func main() {
	install := flag.Bool("install", false, "install without a window, as administrator")
	user := flag.String("user", "", "with --install, account of the TV (default: the current one)")
	desktopIcon := flag.Bool("desktop", false, "with --install, add a shortcut on the desktop")
	jellyfin := flag.Bool("jellyfin", false, "with --install, install Jellyfin Media Player too")
	voiceRuntime := flag.Bool("voice-runtime", false, "with --install, install what the speech recognition needs")
	tracing := flag.Bool("tracing", false, "with --install, turn Bluetooth tracing on if the driver of the remote does not serve")
	filter := flag.Bool("remote-filter", false, "with --install, install the driver of the remote and trust its certificate")
	stopTracing := flag.Bool("stop-tracing", false, "with --install, turn Bluetooth tracing off once the driver has proved to work")
	flag.Parse()
	if *install {
		err := installPrograms(setup.Options{
			User: *user, Desktop: *desktopIcon, EnableTracing: *tracing, StopTracing: *stopTracing,
		}, *filter, *jellyfin, *voiceRuntime)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tivilauncher-setup:", err)
		}
		os.Exit(setup.ExitCode(err))
	}
	s := &Setup{}
	if err := desktop.Run(desktop.Window{
		Title: "TiviLauncher", Page: "/setup.html", Width: 860, Height: 760,
		Service: application.NewService(s),
		Ready:   func(w *application.WebviewWindow) { s.window = w },
	}); err != nil {
		os.Exit(1)
	}
}

// installPrograms completes the options with the content of this program.
func installPrograms(options setup.Options, filter, jellyfin, voiceRuntime bool) (err error) {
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
	options.Files, options.Version, options.SessionName, options.Out = files, update.Version, bridgestate.TraceSession, file
	options.Started = func() bool { return bridgestate.Held(bridgestate.Instance) }
	options.Ready = func() bool { return bridgestate.Held(bridgestate.Ready) }
	if filter {
		driver, err := payload.ReadFile("payload/remote-filter.zip")
		if err == nil {
			err = extras.RemoteFilter.Check(driver)
		}
		if err != nil {
			return errors.Join(errors.New("this program was built without the driver of the remote"), err)
		}
		options.RemoteFilter = driver
	}
	err = setup.Install(options)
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
	// TiviLauncher is installed whatever happens to these: the page looks for them.
	for _, wanted := range []struct {
		extra extras.Extra
		yes   bool
	}{
		{extras.Jellyfin, jellyfin && !appInstalled(extras.Jellyfin)},
		{extras.VoiceRuntime, voiceRuntime && extras.VoiceRuntimeMissing()},
	} {
		if !wanted.yes {
			continue
		}
		if err := wanted.extra.Install(context.Background(), dir, nil); err != nil {
			log.Error("not installed", "name", wanted.extra.Name, "error", err)
		} else {
			log.Info("installed", "name", wanted.extra.Name)
		}
	}
	return err
}

// Setup is what the page can do.
type Setup struct {
	window  *application.WebviewWindow
	percent atomic.Int64 // of the current download, 0 when unknown
}

// State describes the PC before the installation.
type State struct {
	Version       string `json:"version"`
	Installed     bool   `json:"installed"`
	OldVersion    bool   `json:"oldVersion"`    // under the former name
	Tracing       bool   `json:"tracing"`       // the Bluetooth trace is on already
	Filter        bool   `json:"filter"`        // the driver serves the remote, or will once it is paired
	FilterOld     bool   `json:"filterOld"`     // but this program holds a newer version
	Administrator bool   `json:"administrator"` // the current account is one
	Desktop       bool   `json:"desktop"`       // the shortcut is there
	VacuumTube    bool   `json:"vacuumTube"`    // installed already
	Jellyfin      bool   `json:"jellyfin"`      // the same
	Voice         bool   `json:"voice"`         // the speech recognition
	Speech        bool   `json:"speech"`        // the voices of the assistant
	Ollama        bool   `json:"ollama"`
	Assistant     bool   `json:"assistant"` // Ollama and its model
}

// State returns it.
func (*Setup) State(ctx context.Context) State {
	ollama, model := assistant.Installed(ctx)
	voiceDir, voiceErr := voiceDir()
	speechDir, speechErr := speechDir()
	administrator, err := shell.IsAdministrator()
	filter, serves := remotefilter.Serves()
	return State{
		Filter: serves, FilterOld: serves && remotefilter.Older(filter, extras.RemoteFilterVersion),
		Version: update.Version, Installed: installed(), OldVersion: setup.OldVersion(),
		Tracing: etw.CheckBluetoothTracing() == nil, Administrator: administrator || err != nil,
		Desktop: setup.OnDesktop(), VacuumTube: appInstalled(extras.VacuumTube), Jellyfin: appInstalled(extras.Jellyfin),
		Voice: voiceErr == nil && voice.Installed(voiceDir), Speech: speechErr == nil && speech.Installed(speechDir), Ollama: ollama, Assistant: ollama && model,
	}
}

// voiceDir is where the launcher looks for the speech recognition.
func voiceDir() (string, error) {
	data, err := localData()
	return filepath.Join(data, "whisper"), err
}

// speechDir is where it looks for the voices of the assistant.
func speechDir() (string, error) {
	data, err := localData()
	return filepath.Join(data, speech.Folder), err
}

func localData() (string, error) {
	cache, err := os.UserCacheDir() // %LOCALAPPDATA%
	return filepath.Join(cache, "TiviLauncher"), err
}

// appInstalled looks where the default settings expect the application.
func appInstalled(e extras.Extra) bool {
	for _, app := range config.DefaultLauncher().Apps {
		if app.ID == e.ID {
			return apps.Installed(app)
		}
	}
	return false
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
	resultFilter  = "filter"
	resultFailed  = "failed"
)

// Choices is what Install adds to the programs.
type Choices struct {
	Desktop     bool `json:"desktop"`
	Jellyfin    bool `json:"jellyfin"`
	Voice       bool `json:"voice"`       // only what it needs from an administrator
	Tracing     bool `json:"tracing"`     // agreed to
	Filter      bool `json:"filter"`      // the driver and its certificate, agreed to
	StopTracing bool `json:"stopTracing"` // once the driver works
}

// Install asks for the administrator rights and installs the programs. State then
// tells whether Jellyfin, which needs the same rights, is there.
func (s *Setup) Install(c Choices) string {
	exe, err := os.Executable()
	if err != nil {
		return resultFailed
	}
	// Named, because another administrator may answer.
	user, err := setup.CurrentUser()
	if err != nil {
		return resultFailed
	}
	args := []string{"--install", "--user", user}
	for _, option := range []struct {
		chosen bool
		name   string
	}{
		{c.Desktop, "--desktop"}, {c.Jellyfin, "--jellyfin"}, {c.Voice, "--voice-runtime"},
		{c.Tracing, "--tracing"}, {c.Filter, "--remote-filter"}, {c.StopTracing, "--stop-tracing"},
	} {
		if option.chosen {
			args = append(args, option.name)
		}
	}
	code, err := elevate.Run(uintptr(s.window.NativeWindow()), exe, args...)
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
		setup.ErrRemoteFilter: resultFilter,
	} {
		if err == reason { //nolint:errorlint // Reason returns them as they are
			return result
		}
	}
	return resultFailed
}

// Names of what InstallExtra installs.
const (
	extraVacuumTube = "vacuumTube"
	extraVoice      = "voice"
	extraSpeech     = "speech"
	extraOllama     = "ollama"
	extraModel      = "model"
)

// InstallExtra installs for the current account, hence not from the elevated
// program, which another administrator may run.
func (s *Setup) InstallExtra(ctx context.Context, name string) error {
	s.percent.Store(0)
	defer s.percent.Store(0)
	err := s.installExtra(ctx, name)
	if err != nil {
		logFailure(name, err)
	}
	return err
}

func (s *Setup) installExtra(ctx context.Context, name string) error {
	progress := func(done, total int64) { s.percent.Store(done * 100 / total) }
	switch name {
	case extraVacuumTube:
		return extras.VacuumTube.Install(ctx, "", progress)
	case extraOllama:
		return extras.Ollama.Install(ctx, "", progress)
	case extraModel:
		return assistant.PullDefault(ctx, progress)
	case extraVoice:
		dir, err := voiceDir()
		if err != nil {
			return err
		}
		return extras.InstallVoice(ctx, dir)
	case extraSpeech:
		dir, err := speechDir()
		if err != nil {
			return err
		}
		return extras.InstallSpeech(ctx, dir)
	}
	return fmt.Errorf("unknown: %q", name)
}

// Progress returns the percentage of the current download, 0 when unknown.
func (s *Setup) Progress() int64 { return s.percent.Load() }

// logFailure writes next to the logs of the launcher: only administrators can
// write in the other one.
func logFailure(name string, failure error) {
	data, err := localData()
	if err != nil {
		return
	}
	file, err := logfile.Open(filepath.Join(data, "logs", logName), logBytes, logBackups)
	if err != nil {
		return
	}
	defer file.Close()
	slog.New(slog.NewJSONHandler(file, nil)).Error("not installed", "name", name, "error", failure)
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
