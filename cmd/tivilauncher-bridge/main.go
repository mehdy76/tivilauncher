// Command tivilauncher-bridge turns the buttons of the Xiaomi remote into standard
// keystrokes. On Windows it reads the Bluetooth reports, because the HID driver drops or
// garbles them. On Linux it reads the input device, and keeps it from everybody else.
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

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/config"
	"tivilauncher/internal/logfile"
)

const (
	logName    = "bridge.log"
	logBytes   = 1 << 20
	logBackups = 3
)

func main() {
	if err := dispatch(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "tivilauncher-bridge:", err)
		os.Exit(exitCode(err))
	}
}

type runFlags struct {
	diagnose  bool
	anyHandle bool // on Windows only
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
	platformFlags(flags, &f)
	flags.StringVar(&f.config, "config", "", configHelp)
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
	cfg, err := loadConfig(f.config, log)
	if err != nil {
		return err
	}
	release, err := bridgestate.Hold(bridgestate.Instance)
	if errors.Is(err, bridgestate.ErrHeld) {
		return errRunning
	}
	if err != nil {
		return err
	}
	defer release()
	if f.anyHandle {
		cfg.Remote.Handle = 0
	}
	b := &bridge{cfg: cfg.Remote, flush: cfg.FlushInterval, log: log}

	ctx, stop := signal.NotifyContext(context.Background(), stopSignals...)
	defer stop()
	if !f.diagnose {
		return supervise(ctx, log, b.run, isPermanent, now, sleep)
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

// loadConfig only tolerates a missing file at the default locations.
func loadConfig(path string, log *slog.Logger) (config.Bridge, error) {
	if path != "" {
		return config.Load(path)
	}
	paths, err := configPaths()
	if err != nil {
		return config.Bridge{}, err
	}
	for _, path := range paths {
		if cfg, err := config.Load(path); !errors.Is(err, fs.ErrNotExist) {
			return cfg, err
		}
	}
	log.Info("no configuration file, using defaults")
	return config.Default(), nil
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
