package main

import (
	"errors"
	"fmt"
	"os"

	"tivilauncher/internal/firewall"
	"tivilauncher/internal/shell"
)

const usage = `Usage, from the account of the TV and without sudo:
  tivilauncher-shell install    log this account in to TiviLauncher when the PC starts
  tivilauncher-shell uninstall  give the login screen back when the PC starts
  tivilauncher-shell status     show what the PC starts on
  tivilauncher-shell run        what the session starts: the launcher, supervised
`

// What the package runs as root, see packaging/linux/postinst and prerm.
const (
	packageInstalled = "package-installed"
	packageRemoved   = "package-removed"
)

func dispatchSystem(args []string) (done bool, err error) {
	if len(args) != 1 {
		return false, nil
	}
	switch args[0] {
	case shell.AutologinOn, shell.AutologinOff:
		code, err := shell.RunAsRoot(args[0])
		if err != nil {
			fmt.Fprintln(os.Stderr, "tivilauncher-shell:", err)
		}
		os.Exit(code)
	case packageInstalled:
		return true, firewall.Allow("")
	case packageRemoved:
		_, err := shell.RunAsRoot(shell.AutologinOff)
		return true, errors.Join(err, firewall.Remove())
	}
	return false, nil
}
