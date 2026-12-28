package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/etw"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/update"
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

var (
	stopSignals = []os.Signal{os.Interrupt}

	errRunning = fmt.Errorf("another bridge is already running; to pause the installed one, run \"%s stop\" as administrator", programs.Bridge)
)

func exitCode(err error) int { return setup.ExitCode(err) }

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

func platformFlags(flags *flag.FlagSet, f *runFlags) {
	flags.BoolVar(&f.anyHandle, "any-handle", false, "accept every attribute handle, e.g. to find the new one after pairing again")
}

const configHelp = "configuration file (default: " + setup.ConfigName + " next to the program, if any)"

// configPaths are the places of the configuration, the first one found being used.
func configPaths() ([]string, error) {
	dir, err := programDir()
	return []string{filepath.Join(dir, setup.ConfigName)}, err
}

// isPermanent spares pointless restarts: rights do not change while running.
func isPermanent(err error) bool { return errors.Is(err, etw.ErrAccessDenied) }

func programDir() (string, error) {
	path, err := os.Executable()
	return filepath.Dir(path), err
}
