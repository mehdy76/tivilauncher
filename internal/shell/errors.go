package shell

import "errors"

// Reasons why Install refuses.
var (
	ErrNotInstalled = errors.New("TiviLauncher is not installed")
	ErrNoRescue     = errors.New("no other administrator would keep a desktop")
	ErrOtherShell   = errors.New("another program already replaces the desktop")
	// ErrNoLoginScreen is for Linux.
	ErrNoLoginScreen = errors.New("automatic login is only known for LightDM and GDM")
)

// Account is an account whose desktop is replaced.
type Account struct {
	SID  string // its number on Linux
	Name string
	File string // says so
}
