package shell

import (
	"errors"
	"os/exec"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

const (
	desktopTimeout = 20 * time.Second
	smShuttingDown = 0x2000
)

var procGetSystemMetrics = windows.NewLazySystemDLL("user32.dll").NewProc("GetSystemMetrics")

// SessionEnded waits while Windows logs off or shuts down, and returns true if
// another program cancelled that. It returns false at once otherwise.
func SessionEnded() bool {
	ending := func() bool {
		result, _, _ := procGetSystemMetrics.Call(smShuttingDown)
		return result != 0
	}
	if !ending() {
		return false
	}
	for ending() {
		time.Sleep(time.Second)
	}
	return true
}

// HasDesktop tells whether the Windows desktop runs in this session.
func HasDesktop() bool { return windows.GetShellWindow() != 0 }

// StartDesktop starts the Windows desktop unless it is already there.
func StartDesktop() error {
	if HasDesktop() {
		return nil
	}
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	me, err := currentAccount()
	if err != nil {
		return err
	}
	return winlogon.suspended(func() bool { return isMarked(me.sid) }, func() error {
		if err := exec.Command(filepath.Join(dir, "explorer.exe")).Start(); err != nil {
			return err
		}
		for deadline := time.Now().Add(desktopTimeout); !HasDesktop(); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(deadline) {
				return errors.New("the desktop did not appear")
			}
		}
		return nil
	})
}
