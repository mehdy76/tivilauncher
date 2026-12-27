package preferences

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tivilauncher/internal/elevate"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/shell"
)

// Installed tells whether the programs are in their folder, and not only a copy of them.
func Installed() bool {
	dir, err := programs.Dir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, programs.Bridge))
	return err == nil
}

// Boots tells whether this account starts on the launcher.
func Boots() bool {
	on, _ := shell.Enabled()
	return on
}

// Reasons why SetBoots refuses.
const (
	bootsNotInstalled = "not-installed"
	bootsNoRescue     = "no-rescue"
	bootsOtherShell   = "other-shell"
	bootsFailed       = "failed"
)

// SetBoots makes this account start on the launcher, or on the desktop, from its next
// logon. It returns why it cannot, or "".
func SetBoots(on bool) string {
	change := shell.Uninstall
	if on {
		change = shell.Install
	}
	return bootsReason(change(io.Discard))
}

func bootsReason(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, shell.ErrNotInstalled):
		return bootsNotInstalled
	case errors.Is(err, shell.ErrNoRescue):
		return bootsNoRescue
	case errors.Is(err, shell.ErrOtherShell):
		return bootsOtherShell
	}
	return bootsFailed
}

// Results of Uninstall.
const (
	uninstallDone    = "done"
	uninstallRefused = "refused"
	uninstallAccount = "account" // one still starts on the launcher
	uninstallFailed  = "failed"
)

// Uninstall removes the programs, after Windows has asked for the administrator rights
// over window. The settings of the account stay.
func Uninstall(window uintptr) string {
	if accounts, err := shell.Accounts(); err != nil || len(accounts) > 0 {
		return uninstallAccount
	}
	dir, err := programs.Dir()
	if err != nil {
		return uninstallFailed
	}
	code, err := elevate.Run(window, filepath.Join(dir, programs.BridgeWindowless), "uninstall")
	switch {
	case errors.Is(err, elevate.ErrRefused):
		return uninstallRefused
	case err != nil:
		return uninstallFailed
	}
	switch reason := setup.Reason(code); {
	case reason == nil:
		return uninstallDone
	case errors.Is(reason, setup.ErrOtherAccount):
		return uninstallAccount
	}
	return uninstallFailed
}

// Reset puts the settings file aside, for the defaults to apply. Nothing is deleted.
func Reset(path string) error {
	return os.Rename(path, strings.TrimSuffix(path, ".json")+time.Now().Format("-20060102-150405")+".json")
}
