// Command tivilauncher is the home screen: it launches the TV applications and takes
// over again when they close or when Home is pressed. It must not be elevated.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/frontend"
	"tivilauncher/internal/apps"
	"tivilauncher/internal/assistant"
	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/config"
	"tivilauncher/internal/fart"
	"tivilauncher/internal/hotkey"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/power"
	"tivilauncher/internal/preferences"
	"tivilauncher/internal/remote"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/shortcuts"
	"tivilauncher/internal/speech"
	"tivilauncher/internal/twitch"
	"tivilauncher/internal/video"
)

const (
	instanceMutex = `Local\TiviLauncher`
	logBytes      = 1 << 20
	logBackups    = 3
	quitTimeout   = 5 * time.Second
	sourceTimeout = 2 * time.Second
)

func main() {
	exitCode, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher:", err)
		exitCode = max(exitCode, 1)
	}
	exit(exitCode)
}

// exit ends the program with a code that tivilauncher-shell reads.
func exit(code int) {
	if code == shell.ExitRestart && !bridgestate.Held(shell.Instance) {
		// Nobody else would start it again.
		if exe, err := os.Executable(); err == nil {
			_ = exec.Command(exe, append(os.Args[1:], "--wait")...).Start()
		}
	}
	os.Exit(code)
}

// run returns the exit code that the user's choice asks for.
func run() (exitCode int, err error) {
	configPath := flag.String("config", "", `configuration file (default: %APPDATA%\TiviLauncher\launcher.json, if any)`)
	windowed := flag.Bool("windowed", false, "show a normal window, for development")
	wait := flag.Bool("wait", false, "wait for the previous launcher to end")
	firewallOnly := flag.Bool("open-firewall", false, "let phones through the firewall, as an administrator, and stop")
	castFirewall := flag.String("open-cast-firewall", "", "let phones reach this receiver of AirPlay through the firewall, as an administrator, and stop")
	speak := flag.String("speak", "", "say the lines of the standard input with this voice, and stop")
	voices := flag.String("voices", "", "with --speak, the folder of the voices")
	flag.Parse()
	if *firewallOnly {
		return 0, allowThisProgram()
	}
	if *castFirewall != "" {
		return 0, allowReceiver(*castFirewall)
	}
	if *speak != "" {
		return 0, speech.Read(*voices, *speak, os.Stdin)
	}

	release, err := bridgestate.Hold(instanceMutex)
	for deadline := time.Now().Add(2 * quitTimeout); *wait && errors.Is(err, bridgestate.ErrHeld) && time.Now().Before(deadline); {
		time.Sleep(100 * time.Millisecond)
		release, err = bridgestate.Hold(instanceMutex)
	}
	if errors.Is(err, bridgestate.ErrHeld) {
		return 0, errors.New("already running")
	}
	if err != nil {
		return 0, err
	}
	defer release()

	moveError := config.MoveOldFiles()
	local, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return 0, err
	}
	dataDir := filepath.Join(local, "TiviLauncher")
	file, err := logfile.Open(filepath.Join(dataDir, "logs", "tivilauncher.log"), logBytes, logBackups)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	log := slog.New(slog.NewJSONHandler(file, nil))
	if moveError != nil {
		log.Error("the settings of TvShell, the former name, were not all moved", "error", moveError)
	}
	// Wails logs every request at the information level.
	wailsLog := slog.New(slog.NewJSONHandler(file, &slog.HandlerOptions{Level: slog.LevelWarn}))

	explicit := *configPath != ""
	if !explicit {
		if *configPath, err = config.LauncherPath(); err != nil {
			return 0, err
		}
	}
	cfg, configError := loadConfig(*configPath, explicit, log)
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	launcher := newLauncher(cfg, configError, paths{config: *configPath, programs: filepath.Dir(exe), data: dataDir}, log)
	exitCode, err = runApp(launcher, log, wailsLog, filepath.Join(dataDir, "webview"), *windowed)
	if err != nil {
		log.Error("launcher exited", "error", err)
	}
	return exitCode, err
}

func runApp(launcher *Launcher, log, wailsLog *slog.Logger, webviewDir string, windowed bool) (exitCode int, err error) {
	dist, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		return 0, err
	}
	app := application.New(application.Options{
		Name:     "TiviLauncher",
		Logger:   wailsLog,
		Services: []application.Service{application.NewService(launcher)},
		Assets:   application.AssetOptions{Handler: launcher.noisePictures(launcher.photos.Handler(launcher.cast.music.Handler(application.AssetFileServerFS(dist))))},
		// The radio may be asked for aloud, without any key pressed in the page.
		Windows: application.WindowsOptions{WebviewUserDataPath: webviewDir, AdditionalBrowserArgs: []string{"--autoplay-policy=no-user-gesture-required"}},
	})
	options := application.WebviewWindowOptions{
		Name:                       "home",
		Title:                      "TiviLauncher",
		URL:                        "/",
		Width:                      1280,
		Height:                     720,
		BackgroundColour:           application.NewRGB(6, 4, 9),
		DefaultContextMenuDisabled: true,
	}
	if !windowed {
		options.Frameless = true
		options.StartState = application.WindowStateFullscreen
		// The page draws its own background, except over an application.
		options.BackgroundType = application.BackgroundTypeTransparent
		options.BackgroundColour = application.NewRGBA(0, 0, 0, 0)
		options.AlwaysOnTop = true
		options.Windows.HiddenOnTaskbar = true
	}
	home := app.Window.NewWithOptions(options)

	launcher.listModels = assistant.Downloaded
	launcher.suspend, launcher.pauseAll = power.Sleep, func() { launcher.pauseNow() }
	launcher.screenOff = launcher.turnScreenOff
	launcher.finish = launcher.finishApp
	launcher.phonePower = launcher.powerFromPhone
	launcher.sleeper = launcher.newTimer(systemVolume{})
	launcher.emit = func(s Snapshot) { app.Event.Emit("snapshot", s) }
	cover := func() {
		if windowed {
			return
		}
		if err := apps.Cover(uintptr(home.NativeWindow())); err != nil {
			log.Warn("home screen does not fill the screen", "error", err)
		}
	}
	windows := newWindowHands(launcher, home, windowed)
	home.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		cover()
		windows.prepare()
		launcher.comeForward() // the remote only works in front
	})
	launcher.multi.preview = windows.previewing()
	launcher.showHome = func() {
		app.Event.Emit("home") // wakes a dimmed page, which already has the focus
		launcher.comeForward()
	}

	launcher.openFirewall = func() error { return openFirewall(uintptr(home.NativeWindow())) }
	launcher.cast.allow = func(receiver string) error {
		return openCastFirewall(uintptr(home.NativeWindow()), receiver)
	}
	launcher.setBoots = preferences.SetBoots
	launcher.uninstall = func() string { return preferences.Uninstall(uintptr(home.NativeWindow())) }
	launcher.askVoice = func() { app.Event.Emit("voice") }
	launcher.tell = func(event string, data any) { app.Event.Emit(event, data) }
	launcher.quit = func(code int) {
		exitCode = code
		launcher.hush()
		// A launcher stuck while closing is a black screen.
		time.AfterFunc(quitTimeout, func() { exit(code) })
		app.Quit()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go launcher.watchHealth(ctx)
	go launcher.direct(ctx, windows)
	go launcher.sleeper.Run(ctx)
	go launcher.watchScreen(ctx)
	go launcher.watchGibbon(ctx)
	go launcher.watchScream(ctx)
	go func() {
		if err := launcher.showVolume(ctx); err != nil {
			log.Warn("the volume will not show", "error", err)
		}
	}()
	go func() {
		if err := fart.OnPressed(ctx, launcher.pressNoise); err != nil {
			log.Warn("the remote will make no noise", "error", err)
		}
	}()
	go func() {
		if err := twitch.OnAdd(ctx, launcher.addStream); err != nil {
			log.Warn("the player cannot ask for one more channel", "error", err)
		}
	}()
	go func() {
		if err := twitch.OnLeave(ctx, launcher.leavePlayer); err != nil {
			log.Warn("the player cannot go to the corner", "error", err)
		}
	}()
	go func() {
		launcher.streamsChanged() // the player may have been open before the launcher
		if err := twitch.OnStreams(ctx, launcher.streamsChanged); err != nil {
			log.Warn("the player cannot tell which channels it shows", "error", err)
		}
	}()
	go func() {
		launcher.videoChanged() // the player may have been open before the launcher
		if err := video.ListenPlaying(ctx, launcher.videoChanged); err != nil {
			log.Warn("the video player cannot tell what it plays", "error", err)
		}
	}()
	go func() {
		if err := video.ListenLeave(ctx, launcher.leaveVideo); err != nil {
			log.Warn("the video player cannot go to the corner", "error", err)
		}
	}()
	go launcher.runCast(ctx)
	go launcher.followBrowser(ctx)
	go launcher.twitch.FollowPlaying(ctx, filepath.Dir(launcher.livesFile), func() bool { return launcher.isOpen(playerID) })
	go launcher.update.Run(ctx)
	launcher.watchPads(ctx, func(p PadPress) { app.Event.Emit("pad", p) })
	launcher.watchKeys(ctx, func(device string) { app.Event.Emit("device", device) })
	go launcher.watchPage(ctx, home, func() { app.Event.Emit("ping") })
	sourcesDone := make(chan struct{})
	go func() {
		var sources sync.WaitGroup
		sources.Go(func() { launcher.twitch.Run(ctx) })
		sources.Go(func() { launcher.jellyfin.Run(ctx) })
		sources.Go(func() { launcher.youtube.Run(ctx) })
		for _, m := range launcher.modules {
			sources.Go(func() { m.service.Run(ctx) })
		}
		sources.Go(func() { launcher.runNews(ctx) })
		sources.Go(func() { launcher.photos.Run(ctx) })
		sources.Go(func() { launcher.connections.Run(ctx) })
		sources.Go(func() { launcher.phone.Run(ctx) })
		sources.Wait()
		close(sourcesDone)
	}()

	// Sent by the bridge. Without them the launcher still works.
	const homeKey, powerKey, micKey, homeHeldKey = uint32(remote.KeyF24), uint32(remote.KeyF23), uint32(remote.KeyF21), uint32(remote.KeyF20)
	// Never stopped: a key pressed while closing waits for a window that is gone,
	// and stopping would wait for that key. Windows frees them on exit.
	_, err = hotkey.Listen([]uint32{homeKey, powerKey, micKey, homeHeldKey}, hotkey.Once, func(key uint32) {
		launcher.shortcut(map[uint32]shortcuts.Action{
			homeKey: shortcuts.Home, powerKey: shortcuts.Power, micKey: shortcuts.Voice, homeHeldKey: shortcuts.List,
		}[key])
	})
	if err != nil {
		log.Error("the Home, Power and microphone buttons will not work", "error", err)
	}
	if err := launcher.watchShortcuts(ctx); err != nil {
		log.Error("the shortcuts of the keyboard and of the mouse will not work", "error", err)
	}
	log.Info("launcher running", "language", launcher.cfg.UI.Language, "theme", launcher.cfg.UI.Theme, "layout", launcher.cfg.UI.Layout)
	err = app.Run()
	_ = launcher.sleeper.Set(0) // the volume is given back
	launcher.saveScreenTime()
	// It may be saving a session that Twitch has just renewed.
	cancel()
	select {
	case <-sourcesDone:
	case <-time.After(sourceTimeout):
		log.Warn("a service is still busy")
	}
	return exitCode, err
}

// watchPage reloads a home screen that hangs, then starts over.
func (l *Launcher) watchPage(ctx context.Context, home *application.WebviewWindow, ping func()) {
	ticker := time.NewTicker(watchdogInterval)
	defer ticker.Stop()
	var w watchdog
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		// Asked from here: Windows slows down the timers of a page when the screen
		// is off.
		go ping() // may hang as well
		switch w.tick(apps.InFront(), l.alive.Swap(false)) {
		case rescueReload:
			l.log.Error("the home screen hangs, reloading it")
			go home.Reload() // may hang as well
		case rescueRestart:
			l.log.Error("the home screen still hangs, giving up")
			os.Exit(shell.ExitHung) // applications go with it
		}
	}
}

// loadConfig never fails: a TV must start even with broken settings. It reports
// whether the defaults replaced an invalid file, which the home screen shows.
func loadConfig(path string, explicit bool, log *slog.Logger) (cfg config.Launcher, invalid bool) {
	cfg, err := config.LoadLauncher(path)
	if err == nil {
		return cfg, false
	}
	if errors.Is(err, fs.ErrNotExist) && !explicit {
		return config.DefaultLauncher(), false
	}
	log.Error("invalid configuration, using defaults", "error", err)
	return config.DefaultLauncher(), true
}
