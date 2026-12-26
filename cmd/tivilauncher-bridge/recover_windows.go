package main

import (
	"log/slog"
	"strings"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/update"
)

// recoverUpdate undoes an update that a power cut or a logoff interrupted. The
// bridge does it because it starts elevated at each logon. It reports whether
// the caller must start again: its own program was replaced. The caller stays
// the parent, for the scheduled task to stop both.
func recoverUpdate(log *slog.Logger) bool {
	dir, err := programDir()
	if err != nil {
		return false
	}
	if installed, err := programs.Dir(); err != nil || !strings.EqualFold(dir, installed) || !setup.Interrupted(dir) {
		return false
	}
	release, err := bridgestate.Hold(update.Installing)
	if err != nil {
		return false // not interrupted: going on
	}
	defer release() // the supervisor waits for it to start the launcher again
	if err := setup.Recover(dir); err != nil {
		log.Error("cannot undo an interrupted update", "error", err)
		return false
	}
	log.Warn("undid an interrupted update")
	if err := setup.StopLauncher(dir); err != nil {
		log.Error("the launcher still runs the interrupted version", "error", err)
	}
	return true
}
