// Command tivilauncher-bridge turns the Xiaomi remote's Bluetooth reports into
// standard keystrokes, because the Windows HID driver drops or garbles them.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/config"
	"tivilauncher/internal/etw"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/qpc"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/update"
)

const (
	logName    = "bridge.log"
	logBytes   = 1 << 20
	logBackups = 3
)

const usage = `Usage:
  tivilauncher-bridge [flags]            run the bridge
  tivilauncher-bridge install [--user X] install TiviLauncher, start the bridge at logon (administrator)
  tivilauncher-bridge stop|start         pause or resume the installed bridge (administrator)
  tivilauncher-bridge uninstall          remove it (administrator)
  tivilauncher-bridge status             show what is installed and running
  tivilauncher-bridge tracing on|off     change the Windows Bluetooth trace setting (administrator)

Flags:
`

func main() {
	if err := dispatch(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "tivilauncher-bridge:", err)
		os.Exit(setup.ExitCode(err))
	}
}

func dispatch(args []string) error {
	if len(args) == 0 {
		return run(args)
	}
	switch args[0] {
	case "install":
		return install(args[1:])
	case "uninstall", "status", "stop", "start":
		if len(args) > 1 {
			return fmt.Errorf("%s takes no argument", args[0])
		}
		options, err := setupOptions()
		if err != nil {
			return err
		}
		return map[string]func(setup.Options) error{
			"uninstall": setup.Uninstall, "status": setup.Status, "stop": setup.Stop, "start": setup.Start,
		}[args[0]](options)
	case "tracing":
		return tracing(args[1:])
	}
	return run(args)
}

func install(args []string) error {
	flags := flag.NewFlagSet("install", flag.ContinueOnError)
	user := flags.String("user", "", "account to run for, if not the current one")
	if err := parse(flags, args); err != nil {
		return err
	}
	options, err := setupOptions()
	if err != nil {
		return err
	}
	options.User = *user
	return setup.Install(options)
}

func tracing(args []string) error {
	if len(args) != 1 || (args[0] != "on" && args[0] != "off") {
		return errors.New(`expected "tracing on" or "tracing off"`)
	}
	if err := etw.SetBluetoothTracing(args[0] == "on"); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return errors.New("this command must run as administrator")
		}
		return err
	}
	fmt.Printf("Bluetooth tracing is %s. Restart Windows to apply.\n", args[0])
	return nil
}

func setupOptions() (setup.Options, error) {
	dir, err := programDir()
	return setup.Options{
		SourceDir:   dir,
		Version:     update.Version,
		SessionName: bridgestate.TraceSession,
		Started:     func() bool { return bridgestate.Held(bridgestate.Instance) },
		Ready:       func() bool { return bridgestate.Held(bridgestate.Ready) },
		Out:         os.Stdout,
	}, err
}

type runFlags struct {
	diagnose  bool
	anyHandle bool
	presses   int
	report    string
	config    string
	logDir    string
}

func run(args []string) error {
	var f runFlags
	flags := flag.NewFlagSet("tivilauncher-bridge", flag.ContinueOnError)
	flags.Usage = func() {
		fmt.Fprint(flags.Output(), usage)
		flags.PrintDefaults()
	}
	flags.BoolVar(&f.diagnose, "diagnose", false, "print each button with its latency, then a summary")
	flags.IntVar(&f.presses, "presses", 0, "with --diagnose, stop after this many presses (0 = until Ctrl+C)")
	flags.StringVar(&f.report, "report", "", "with --diagnose, also write the output to this file")
	flags.BoolVar(&f.anyHandle, "any-handle", false, "accept every attribute handle, e.g. to find the new one after pairing again")
	flags.StringVar(&f.config, "config", "", "configuration file (default: "+setup.ConfigName+" next to the program, if any)")
	flags.StringVar(&f.logDir, "log-dir", "", "log to a rotated JSON file in this directory instead of the console")
	if err := parse(flags, args); err != nil {
		return err
	}
	if !f.diagnose && (f.presses != 0 || f.report != "") {
		return errors.New("--presses and --report require --diagnose")
	}

	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if f.logDir != "" {
		file, err := logfile.Open(filepath.Join(f.logDir, logName), logBytes, logBackups)
		if err != nil {
			return err
		}
		defer file.Close()
		log = slog.New(slog.NewJSONHandler(file, nil))
	}
	// Asked first: Windows may give the new name of a program that was replaced.
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if f.logDir != "" && recoverUpdate(log) {
		return exec.Command(exe, os.Args[1:]...).Run()
	}
	err = start(f, log)
	if err != nil && f.logDir != "" {
		// The installed program has no console: this is the only trace left.
		log.Error("bridge exited", "error", err)
	}
	return err
}

func start(f runFlags, log *slog.Logger) (err error) {
	if err := etw.CheckBluetoothTracing(); err != nil {
		return fmt.Errorf("%w\nAs administrator, run \"%s tracing on\", then restart Windows", err, programs.Bridge)
	}
	cfg, err := loadConfig(f.config, log)
	if err != nil {
		return err
	}
	release, err := bridgestate.Hold(bridgestate.Instance)
	if errors.Is(err, bridgestate.ErrHeld) {
		return fmt.Errorf("another bridge is already running; to pause the installed one, run \"%s stop\" as administrator", programs.Bridge)
	}
	if err != nil {
		return err
	}
	defer release()
	if f.anyHandle {
		cfg.Remote.Handle = 0
	}
	b := &bridge{cfg: cfg.Remote, flush: cfg.FlushInterval, log: log}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if !f.diagnose {
		return supervise(ctx, log, b.run, isPermanent, qpc.Now, sleep)
	}

	b.diagnose = newDiagnosis()
	b.presses = f.presses
	b.out = os.Stdout
	if f.report != "" {
		file, err := os.Create(f.report)
		if err != nil {
			return err
		}
		defer file.Close()
		b.out = io.MultiWriter(os.Stdout, file)
	}
	fmt.Fprintln(b.out, "Press the remote's buttons. Ctrl+C to finish.")
	err = b.run(ctx)
	return errors.Join(err, b.diagnose.write(b.out, b.engine.Stats()))
}

// isPermanent spares pointless restarts: rights do not change while running.
func isPermanent(err error) bool { return errors.Is(err, etw.ErrAccessDenied) }

// loadConfig only tolerates a missing file at the default location.
func loadConfig(path string, log *slog.Logger) (config.Bridge, error) {
	if path != "" {
		return config.Load(path)
	}
	dir, err := programDir()
	if err != nil {
		return config.Bridge{}, err
	}
	cfg, err := config.Load(filepath.Join(dir, setup.ConfigName))
	if errors.Is(err, fs.ErrNotExist) {
		log.Info("no configuration file, using defaults")
		return config.Default(), nil
	}
	return cfg, err
}

func programDir() (string, error) {
	path, err := os.Executable()
	return filepath.Dir(path), err
}

func parse(flags *flag.FlagSet, args []string) error {
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	return nil
}
