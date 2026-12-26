package shell

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tivilauncher/internal/programs"
)

// Reasons why Install refuses.
var (
	ErrNotInstalled = errors.New("TiviLauncher is not installed")
	ErrNoRescue     = errors.New("no other administrator would keep a desktop")
	ErrOtherShell   = errors.New("another program already replaces the desktop")
)

// Install makes the launcher replace the desktop of the current account, from
// its next logon on. Running it again changes nothing.
func Install(out io.Writer) error {
	me, err := currentAccount()
	if err != nil {
		return err
	}
	logged, err := sessionUser()
	if err != nil {
		return err
	}
	if !strings.EqualFold(logged, me.name) {
		return fmt.Errorf("%s is logged on, but this command runs as %s: use a PowerShell that is not elevated", logged, me.name)
	}
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	for _, name := range []string{programs.Launcher, programs.ShellWindowless} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("%w: %w\nRun \"%s install\" first", ErrNotInstalled, err, programs.Bridge)
		}
	}
	admins, err := administrators()
	if err != nil {
		return err
	}
	replaced, err := Accounts()
	if err != nil {
		return err
	}
	if err := checkRescue(me, withDesktop(admins, replaced)); err != nil {
		return err
	}
	value, err := winlogon.get()
	if err != nil {
		return err
	}
	if value != "" && !isOurs(value) {
		return fmt.Errorf("%w: %s", ErrOtherShell, value)
	}
	// The marker first: without it, removing the programs would leave this
	// account with nothing to start.
	if err := mark(me); err != nil {
		return err
	}
	if err := winlogon.set(command(dir)); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s will start on TiviLauncher from the next logon.\n", me.name)
	if !slices.ContainsFunc(admins, func(a account) bool { return a.sid == me.sid }) {
		fmt.Fprintf(out, "WARNING: %s is not an administrator, so the remote will not work there.\n", me.name)
	}
	fmt.Fprintf(out, "\nIf the screen stays empty: Ctrl+Shift+Esc, Run new task, then\n  \"%s\" uninstall\nand log on again.\n",
		filepath.Join(dir, programs.Shell))
	return nil
}

// checkRescue makes sure that somebody can still repair the PC from a desktop.
func checkRescue(me account, admins []account) error {
	if slices.ContainsFunc(admins, func(a account) bool { return a.sid != me.sid }) {
		return nil
	}
	return fmt.Errorf("%w: %s is the only one enabled; create another account for the TV and run this command there", ErrNoRescue, me.name)
}

func withDesktop(admins []account, replaced []Account) []account {
	return slices.DeleteFunc(slices.Clone(admins), func(a account) bool {
		return slices.ContainsFunc(replaced, func(r Account) bool { return r.SID == a.sid })
	})
}

func command(dir string) string {
	return `"` + filepath.Join(dir, programs.ShellWindowless) + `" run`
}

// Enabled reports whether the current account starts on the launcher.
func Enabled() (bool, error) {
	value, err := winlogon.get()
	return isOurs(value), err
}

// IsAdministrator reports whether the current account is one, elevated or not.
// The remote only works there.
func IsAdministrator() (bool, error) {
	me, err := currentAccount()
	if err != nil {
		return false, err
	}
	admins, err := administrators()
	return slices.ContainsFunc(admins, func(a account) bool { return a.sid == me.sid }), err
}

// Uninstall gives the current account its desktop back, from its next logon on.
// It succeeds when there is nothing to undo.
func Uninstall(out io.Writer) error {
	me, err := currentAccount()
	if err != nil {
		return err
	}
	value, err := winlogon.get()
	if err != nil {
		return err
	}
	if isOurs(value) {
		if err := winlogon.clear(); err != nil {
			return err
		}
	}
	if err := unmark(me); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s will start on the desktop from the next logon.\n", me.name)
	return nil
}

// Status describes the current account.
func Status(out io.Writer, running bool) error {
	me, err := currentAccount()
	if err != nil {
		return err
	}
	value, err := winlogon.get()
	if err != nil {
		return err
	}
	admins, err := administrators()
	if err != nil {
		return err
	}
	replaced, err := Accounts()
	if err != nil {
		return err
	}
	starts := "desktop"
	switch {
	case isOurs(value):
		starts = "TiviLauncher"
	case value != "":
		starts = value
	}
	now := "desktop"
	if running {
		now = "TiviLauncher"
	}
	rescue := "no"
	for _, admin := range withDesktop(admins, replaced) {
		if admin.sid != me.sid {
			rescue = "yes (" + admin.name + ")"
		}
	}
	fmt.Fprintf(out, "account        %s\nstarts on      %s\nnow on         %s\nrescue account %s\n", me.name, starts, now, rescue)
	return nil
}

// Account is an account whose desktop is replaced.
type Account struct {
	SID  string
	Name string
	File string // says so
}

// Accounts lists them. Their own settings cannot be read from another account,
// hence the marker files.
func Accounts() ([]Account, error) {
	dir, err := markerDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var accounts []Account
	for _, entry := range entries {
		file := filepath.Join(dir, entry.Name())
		name, readErr := os.ReadFile(file)
		err = errors.Join(err, readErr)
		accounts = append(accounts, Account{SID: entry.Name(), Name: string(name), File: file})
	}
	return accounts, err
}

// isMarked errs on the side of the desktop.
func isMarked(sid string) bool {
	dir, err := markerDir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, sid))
	return err == nil
}

func markerDir() (string, error) {
	dir, err := programs.SharedDir()
	return filepath.Join(dir, "shell-accounts"), err
}

func mark(a account) error {
	dir, err := markerDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, a.sid), []byte(a.name), 0o644)
}

func unmark(a account) error {
	dir, err := markerDir()
	if err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, a.sid)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// Both stay when something else is in there.
	_ = os.Remove(dir)
	_ = os.Remove(filepath.Dir(dir))
	return nil
}
