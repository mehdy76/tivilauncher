package etw

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// restartKey exists from a change of the settings to the next start of Windows,
// which forgets it by itself because it is volatile.
const restartKey = `SOFTWARE\TiviLauncherRestart`

const optionVolatile = 1

var procRegCreateKeyEx = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegCreateKeyExW")

func markRestart() error {
	name, err := windows.UTF16PtrFromString(restartKey)
	if err != nil {
		return err
	}
	var key windows.Handle
	if code, _, _ := procRegCreateKeyEx.Call(uintptr(windows.HKEY_LOCAL_MACHINE), uintptr(unsafe.Pointer(name)), 0, 0,
		optionVolatile, windows.KEY_READ, 0, uintptr(unsafe.Pointer(&key)), 0); code != 0 {
		return fmt.Errorf("HKLM\\%s: %w", restartKey, windows.Errno(code))
	}
	return windows.RegCloseKey(key)
}

// RestartNeeded reports whether the trace was turned on since Windows started.
func RestartNeeded() bool {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, restartKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	_ = key.Close()
	return true
}
