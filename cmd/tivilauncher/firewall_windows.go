package main

import (
	"fmt"
	"os"

	"tivilauncher/internal/elevate"
	"tivilauncher/internal/firewall"
)

// openFirewall lets phones in, for this program. Windows asks for an
// administrator, only if a rule is missing. owner is the window of the launcher.
func openFirewall(owner uintptr) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if allowed, err := firewall.Allowed(exe); err == nil && allowed {
		return nil
	}
	code, err := elevate.Run(owner, exe, "--open-firewall")
	if err == nil && code != 0 {
		err = fmt.Errorf("exit code %d", code)
	}
	return err
}

// allowThisProgram is what the elevated copy does, and nothing else.
func allowThisProgram() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return firewall.Allow(exe)
}
