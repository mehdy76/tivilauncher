// Package power puts the PC to sleep, restarts it or shuts it down.
package power

import (
	"fmt"

	"golang.org/x/sys/windows"
)

var procSetSuspendState = windows.NewLazySystemDLL("powrprof.dll").NewProc("SetSuspendState")

// A frozen application must not leave the TV on a "programs need to close"
// screen, which the remote could not dismiss.
const (
	exitFlags  = windows.EWX_FORCEIFHUNG
	exitReason = windows.SHTDN_REASON_MAJOR_OTHER | windows.SHTDN_REASON_FLAG_PLANNED
)

// Sleep returns once the PC has woken up.
func Sleep() error {
	if err := allowShutdown(); err != nil {
		return err
	}
	// Not hibernation, nothing forced, wake-up timers left enabled.
	if ok, _, err := procSetSuspendState.Call(0, 0, 0); byte(ok) == 0 { // a one-byte BOOLEAN
		return fmt.Errorf("SetSuspendState: %w", err)
	}
	return nil
}

// Restart returns as soon as Windows accepts to restart.
func Restart() error { return exit(windows.EWX_REBOOT) }

// ShutDown returns as soon as Windows accepts to shut down.
func ShutDown() error { return exit(windows.EWX_POWEROFF) }

func exit(action uint32) error {
	if err := allowShutdown(); err != nil {
		return err
	}
	if err := windows.ExitWindowsEx(action|exitFlags, exitReason); err != nil {
		return fmt.Errorf("ExitWindowsEx: %w", err)
	}
	return nil
}

// allowShutdown enables a privilege that every user has, but turned off.
func allowShutdown() error {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(),
		windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &token); err != nil {
		return fmt.Errorf("OpenProcessToken: %w", err)
	}
	defer token.Close()
	privileges := windows.Tokenprivileges{PrivilegeCount: 1}
	privileges.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr("SeShutdownPrivilege"),
		&privileges.Privileges[0].Luid); err != nil {
		return fmt.Errorf("LookupPrivilegeValue: %w", err)
	}
	if err := windows.AdjustTokenPrivileges(token, false, &privileges, 0, nil, nil); err != nil {
		return fmt.Errorf("AdjustTokenPrivileges: %w", err)
	}
	return nil
}
