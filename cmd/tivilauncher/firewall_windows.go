package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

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

// openCastFirewall does the same for the program that receives AirPlay.
func openCastFirewall(owner uintptr, receiver string) error {
	if allowed, err := firewall.Allowed(receiver); err == nil && allowed {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	code, err := elevate.Run(owner, exe, "--open-cast-firewall="+receiver)
	if err == nil && code != 0 {
		err = fmt.Errorf("exit code %d", code)
	}
	return err
}

// allowReceiver is what the elevated copy does for it. Its path comes from the command
// line, as an administrator may have another account: only that program is let in.
func allowReceiver(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || filepath.Base(path) != airplayProgram {
		return errors.New("not the program that receives AirPlay")
	}
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return errors.New("this program is not there")
	}
	return firewall.AllowCast(path)
}

// allowThisProgram is what the elevated copy does, and nothing else.
func allowThisProgram() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return firewall.Allow(exe)
}
