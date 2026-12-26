// Package elevate runs a program as administrator, after Windows has asked.
package elevate

import (
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrRefused means that the user, or a policy, said no.
var ErrRefused = errors.New("administrator rights refused")

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskNoAsync        = 0x00000100
	coinitApartment       = 0x2
)

type shellExecuteInfo struct { // SHELLEXECUTEINFOW
	size                              uint32
	mask                              uint32
	window                            windows.HWND
	verb, file, parameters, directory *uint16
	show                              int32
	instance                          windows.Handle
	idList                            uintptr
	class                             *uint16
	classKey                          windows.Handle
	hotKey                            uint32
	icon                              windows.Handle
	process                           windows.Handle
}

var procShellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// Run runs exe and waits for its exit code. window owns the question of
// Windows, which would otherwise wait in the taskbar.
func Run(window uintptr, exe string, args ...string) (exitCode uint32, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, coinitApartment); err == nil {
		defer windows.CoUninitialize()
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	parameters, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return 0, err
	}
	info := shellExecuteInfo{
		mask: seeMaskNoCloseProcess | seeMaskNoAsync, window: windows.HWND(window),
		verb: verb, file: file, parameters: parameters, show: windows.SW_HIDE,
	}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return 0, ErrRefused
		}
		return 0, fmt.Errorf("run %s as administrator: %w", exe, err)
	}
	if info.process == 0 {
		return 0, errors.New("no process to wait for")
	}
	defer func() { _ = windows.CloseHandle(info.process) }()
	if _, err := windows.WaitForSingleObject(info.process, windows.INFINITE); err != nil {
		return 0, err
	}
	err = windows.GetExitCodeProcess(info.process, &exitCode)
	return exitCode, err
}
