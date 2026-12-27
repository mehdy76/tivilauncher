// Package signal lets one program of TiviLauncher tell another that something is
// waiting, in the session of the user only.
package signal

import (
	"context"

	"golang.org/x/sys/windows"
)

// Send fails when nobody listens.
func Send(name string) error {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	event, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, wide)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(event) }()
	return windows.SetEvent(event)
}

// Listen calls received after each signal, or several of them, until ctx ends.
func Listen(ctx context.Context, name string, received func()) error {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	event, err := windows.CreateEvent(nil, 0, 0, wide)
	if event == 0 { // else it may only say that it existed
		return err
	}
	defer func() { _ = windows.CloseHandle(event) }()
	// Wakes the wait below up.
	defer context.AfterFunc(ctx, func() { _ = Send(name) })()
	for {
		if _, err := windows.WaitForSingleObject(event, windows.INFINITE); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return nil
		}
		received()
	}
}
