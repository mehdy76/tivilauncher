package power

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procDefWindowProc        = user32.NewProc("DefWindowProcW")
	procGetDesktopWindow     = user32.NewProc("GetDesktopWindow")
	procCallNtPowerInfo      = windows.NewLazySystemDLL("powrprof.dll").NewProc("CallNtPowerInformation")
	errScreenPutsPCToSleep   = errors.New("turning the screen off would put this PC to sleep")
	errUnknownPowerAbilities = errors.New("CallNtPowerInformation failed")
)

const (
	wmSysCommand   = 0x0112
	scMonitorPower = 0xF170
	screenIsOff    = 2

	systemPowerCapabilities = 4
	capabilitiesSize        = 76 // of SYSTEM_POWER_CAPABILITIES
	alwaysOnConnected       = 20 // AoAc, its only byte read here
)

// ScreenOff turns the screens off until the next press. The programs go on.
func ScreenOff() error {
	var able [capabilitiesSize]byte
	if status, _, _ := procCallNtPowerInfo.Call(systemPowerCapabilities, 0, 0, uintptr(unsafe.Pointer(&able)), capabilitiesSize); status != 0 {
		return fmt.Errorf("%w: %#x", errUnknownPowerAbilities, status)
	}
	if able[alwaysOnConnected] != 0 { // modern standby
		return errScreenPutsPCToSleep
	}
	desktop, _, _ := procGetDesktopWindow.Call()
	_, _, _ = procDefWindowProc.Call(desktop, wmSysCommand, scMonitorPower, screenIsOff)
	return nil
}
