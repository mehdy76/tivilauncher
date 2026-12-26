// Package bridgestate names the kernel objects that tell other processes
// whether the bridge runs. They carry no data: keys are the only messages.
package bridgestate

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

// Instance exists as long as a bridge is started, Ready as long as it is
// actually connected to the driver or the trace, and to the keyboard.
const (
	Instance = `Local\TiviLauncherBridge`
	Ready    = `Local\TiviLauncherBridgeReady`
)

// TraceSession is the Bluetooth trace that the bridge reads.
const TraceSession = "TiviLauncherBridge"

// ErrHeld means another process holds the name.
var ErrHeld = errors.New("name already held")

// Hold creates a named mutex, which Windows releases on exit even after a crash.
func Hold(name string) (release func(), err error) {
	handle, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
	if err != nil {
		if handle != 0 {
			_ = windows.CloseHandle(handle)
		}
		// Access is denied when the holder is elevated and this process is not.
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			err = ErrHeld
		}
		return nil, fmt.Errorf("mutex %s: %w", name, err)
	}
	return func() { _ = windows.CloseHandle(handle) }, nil
}

// Held tells whether some process holds the name.
func Held(name string) bool {
	handle, err := windows.OpenMutex(windows.SYNCHRONIZE, false, windows.StringToUTF16Ptr(name))
	if err == nil {
		_ = windows.CloseHandle(handle)
	}
	return err == nil || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
