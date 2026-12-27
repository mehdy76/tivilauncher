// Command tivilauncher-update installs the release that the launcher has downloaded.
// The scheduled task runs it elevated, whenever the launcher asks: it takes no
// input, has no network access and trusts nothing but the signature.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/cookies"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/update"
)

const (
	logBytes   = 1 << 18
	logBackups = 1
	// startTimeout covers closing the previous launcher and starting the new one.
	startTimeout = time.Minute
	checkTimeout = 10 * time.Second
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == update.CheckCommand {
		// It starts, which is all that is asked. The previous version runs this one as
		// administrator once in place: a release only holds programs, and that version may
		// not know about the extension. Failing would refuse the update: the browser does
		// without it.
		if dir, err := programs.Dir(); err == nil && runsFrom(dir) {
			_ = cookies.Put(dir)
		}
		return
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tivilauncher-update:", err)
		os.Exit(1)
	}
}

func runsFrom(dir string) bool {
	exe, err := os.Executable()
	return err == nil && strings.EqualFold(filepath.Dir(exe), filepath.Clean(dir))
}

func run() error {
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	file, err := logfile.Open(filepath.Join(dir, setup.LogDir, "update.log"), logBytes, logBackups)
	if err != nil {
		return err
	}
	defer file.Close()
	log := slog.New(slog.NewJSONHandler(file, nil))
	// The supervisor waits for this before it starts a launcher that stopped.
	release, err := bridgestate.Hold(update.Installing)
	if err != nil {
		log.Error("not started", "error", err)
		return err
	}
	defer release()

	version, err := install(dir, log)
	result := update.Result{Version: version}
	if err != nil {
		result.Error = err.Error()
		log.Error("previous version kept", "version", version, "error", err)
	} else {
		log.Info("installed", "version", version)
	}
	return errors.Join(err, result.Write(dir))
}

func install(dir string, log *slog.Logger) (version string, err error) {
	local, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	version, files, err := update.Load(update.Dir(filepath.Join(local, "TiviLauncher")))
	if err != nil {
		return version, err
	}
	log.Info("installing", "version", version, "from", update.Version)
	return version, setup.Update(setup.Options{
		SessionName: bridgestate.TraceSession,
		Started:     func() bool { return bridgestate.Held(bridgestate.Instance) },
		Ready:       func() bool { return bridgestate.Held(bridgestate.Ready) },
		Out:         io.Discard,
	}, dir, version, files, func() error {
		// Nothing else would notice before the next logon, or the next update.
		for _, name := range []string{programs.ShellWindowless, programs.Updater} {
			ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
			err := exec.CommandContext(ctx, filepath.Join(dir, name), update.CheckCommand).Run()
			cancel()
			if err != nil {
				return fmt.Errorf("%s does not start: %w", name, err)
			}
		}
		return restartLauncher(dir, version)
	})
}

// restartLauncher tells the launcher that the programs are in place, and waits
// for the home screen of the new one.
func restartLauncher(dir, version string) error {
	if err := (update.Result{Version: version}).Write(dir); err != nil {
		return err
	}
	for deadline := time.Now().Add(startTimeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if bridgestate.Held(update.Usable(version)) {
			return nil
		}
	}
	return errors.Join(errors.New("the new home screen did not start"), setup.StopLauncher(dir))
}
