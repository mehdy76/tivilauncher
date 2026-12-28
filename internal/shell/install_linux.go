package shell

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/elevate"
	"tivilauncher/internal/programs"
)

// Commands that this program runs again as root, through pkexec. polkit then tells
// which account asks: it is not an argument.
const (
	AutologinOn  = "autologin-on"
	AutologinOff = "autologin-off"
)

// Exit codes of those commands, for Install to give the reason. pkexec has 126 and 127.
const (
	exitOther       = 10
	exitUnsupported = 11
)

// Install opens the session of TiviLauncher for the current account when the PC starts,
// without a password. The session itself is there as soon as the package is, for
// anybody to choose on the login screen. Running it again changes nothing.
func Install(out io.Writer) error {
	me, err := account()
	if err != nil {
		return err
	}
	dir, err := programs.Dir()
	if err != nil {
		return err
	}
	exe := filepath.Join(dir, programs.Shell)
	if _, err := os.Stat(exe); err != nil {
		return fmt.Errorf("%w: %w\nInstall the package tivilauncher first", ErrNotInstalled, err)
	}
	screen, err := system.loginScreen()
	if err != nil {
		return err
	}
	if on, err := Enabled(); err != nil {
		return err
	} else if !on {
		if err := asRoot(exe, AutologinOn); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "%s will be logged in to TiviLauncher when the PC starts, by %s.\n\n"+
		"WARNING: without a password. Whoever turns this PC on gets this account.\n"+
		"\"Desktop\", in the Power menu, ends the session: the login screen then asks for a\n"+
		"password, and offers the desktops that are installed.\n\n"+
		"If the screen stays empty: Ctrl+Alt+F3, log in, then\n  %s uninstall\n", me.Username, screen, programs.Shell)
	return nil
}

// Uninstall gives the login screen back when the PC starts. It succeeds when there is
// nothing to undo.
func Uninstall(out io.Writer) error {
	me, err := account()
	if err != nil {
		return err
	}
	on, err := Enabled()
	if err != nil {
		return err
	}
	if on {
		dir, err := programs.Dir()
		if err != nil {
			return err
		}
		if err := asRoot(filepath.Join(dir, programs.Shell), AutologinOff); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "%s will have to log in when the PC starts. TiviLauncher stays among the sessions of\n"+
		"the login screen; to remove it from the PC: sudo apt remove tivilauncher\n", me.Username)
	return nil
}

// Enabled reports whether the current account is logged in to the launcher when the PC
// starts.
func Enabled() (bool, error) {
	me, err := account()
	if err != nil {
		return false, err
	}
	state, err := system.read()
	return state != nil && state.User == me.Username, err
}

// Status describes the current account.
func Status(out io.Writer, running bool) error {
	me, err := account()
	if err != nil {
		return err
	}
	state, err := system.read()
	if err != nil {
		return err
	}
	screen, err := system.loginScreen()
	name := screen.String()
	if err != nil {
		name = "unknown"
	}
	starts := "the login screen"
	if state != nil {
		starts = "TiviLauncher, as " + state.User + ", without a password"
	}
	now := "another session"
	if running {
		now = DesktopName
	}
	fmt.Fprintf(out, "account        %s\nlogin screen   %s\nPC starts on   %s\nnow on         %s\n", me.Username, name, starts, now)
	return nil
}

// Accounts lists the one that is logged in when the PC starts, if any.
func Accounts() ([]Account, error) {
	state, err := system.read()
	if state == nil {
		return nil, err
	}
	a := Account{Name: state.User, File: system.path(stateFile)}
	if u, err := user.Lookup(state.User); err == nil {
		a.SID = u.Uid
	}
	return []Account{a}, err
}

// IsAdministrator reports whether the current account may use sudo.
func IsAdministrator() (bool, error) {
	me, err := user.Current()
	if err != nil {
		return false, err
	}
	groups, err := me.GroupIds()
	if err != nil {
		return false, err
	}
	return me.Uid == "0" || slices.ContainsFunc(groups, func(id string) bool {
		group, err := user.LookupGroupId(id)
		return err == nil && (group.Name == "sudo" || group.Name == "admin")
	}), nil
}

func account() (*user.User, error) {
	me, err := user.Current()
	if err == nil && me.Uid == "0" {
		err = errors.New("run this command as the account of the TV, without sudo")
	}
	return me, err
}

// asRoot does not use internal/elevate, whose question a terminal would not show.
func asRoot(exe, command string) error {
	args := []string{exe, command}
	if _, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS); err != nil {
		args = slices.Insert(args, 0, "--disable-internal-agent")
	}
	cmd := exec.Command("/usr/bin/pkexec", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
	err := cmd.Run()
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok {
		return err
	}
	switch exit.ExitCode() {
	case exitOther:
		return fmt.Errorf("%w: see above", ErrOtherShell)
	case exitUnsupported:
		return ErrNoLoginScreen
	case 126, 127:
		return elevate.ErrRefused
	}
	return err
}

// RunAsRoot does what asRoot asks, and returns the exit code.
func RunAsRoot(command string) (exitCode int, err error) {
	if os.Geteuid() != 0 {
		return 1, errors.New("this command must run as root")
	}
	unix.Umask(0o022)
	if command == AutologinOff { // also when the package is removed
		if err := system.disable(); err != nil {
			return 1, err
		}
		return 0, nil
	}
	who, err := user.LookupId(os.Getenv("PKEXEC_UID"))
	if err != nil || who.Uid == "0" {
		return 1, errors.Join(errors.New("no account asked"), err)
	}
	switch err := system.enable(who.Username); {
	case err == nil:
		return 0, nil
	case errors.Is(err, ErrOtherShell):
		return exitOther, err
	case errors.Is(err, ErrNoLoginScreen):
		return exitUnsupported, err
	default:
		return 1, err
	}
}
