package main

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"

	"tivilauncher/internal/elevate"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/shell"
)

func compose(args []string) string { return windows.ComposeCommandLine(args) }

// split cuts a line of arguments the way Windows programs do.
func split(line string) ([]string, error) {
	if strings.TrimSpace(line) == "" {
		return nil, nil // Windows would give the path of this program
	}
	// The first word follows other rules, being a program.
	words, err := windows.DecomposeCommandLine("x " + line)
	if err != nil {
		return nil, err
	}
	return words[1:], nil
}

func noBrowser() bool { return false }

func (*Config) parts() []Part { return []Part{} }

// PickProgram returns the path of a program, or "" if none was chosen.
func (c *Config) PickProgram(title string) string {
	path, err := application.Get().Dialog.OpenFile().SetTitle(title).AddFilter("*.exe", "*.exe").
		AttachToWindow(c.window).PromptForSingleSelection()
	if err != nil {
		return ""
	}
	return path
}

// Results of Uninstall.
const (
	uninstallDone    = "done"
	uninstallRefused = "refused"
	uninstallAccount = "account" // one still starts on the launcher
	uninstallFailed  = "failed"
)

// Uninstall removes the programs, after Windows has asked for the administrator
// rights. The settings of the account stay.
func (c *Config) Uninstall() string {
	if accounts, err := shell.Accounts(); err != nil || len(accounts) > 0 {
		return uninstallAccount
	}
	dir, err := programs.Dir()
	if err != nil {
		return uninstallFailed
	}
	code, err := elevate.Run(uintptr(c.window.NativeWindow()), filepath.Join(dir, programs.BridgeWindowless), "uninstall")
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
