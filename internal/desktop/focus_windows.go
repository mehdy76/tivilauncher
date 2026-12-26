package desktop

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procFindWindow          = user32.NewProc("FindWindowW")
	procShowWindow          = user32.NewProc("ShowWindow")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)

// BringForward shows the window that another instance has opened.
func BringForward(title string) {
	name, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	if window, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(name))); window != 0 {
		_, _, _ = procShowWindow.Call(window, windows.SW_RESTORE)
		_, _, _ = procSetForegroundWindow.Call(window)
	}
}
