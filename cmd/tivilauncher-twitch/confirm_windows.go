package main

import (
	"errors"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"golang.org/x/sys/windows"
)

// Before some channels, Twitch asks to confirm that the user wants to see content for
// certain audiences. Its page belongs to another site, so ours cannot reach the
// button: Windows finds it, as it does for a screen reader.

// confirmNames are the names of that button, in the languages of the launcher. The
// other buttons of the same page, to verify an age or to go back, are not ours to press.
var confirmNames = []string{"Commencer à regarder", "Start Watching", "Regarder quand même", "Watch Anyway"}

// Places in the tables of the interfaces of UIAutomationClient.h.
const (
	elementFromHandle       = 6
	createPropertyCondition = 23
	findFirst               = 5
	currentRectangle        = 43

	nameProperty     = 30005
	scopeDescendants = 4
)

var (
	uiAutomation  = ole.NewGUID("{FF48DBA4-60EF-4201-AA87-54103EEF594E}")
	iUIAutomation = ole.NewGUID("{30CBE57D-D9D0-452A-AB13-7AC5AC4825EE}")

	procClientToScreen = user32.NewProc("ClientToScreen")
)

// call uses a method of an object of Windows, by its place in its table.
func call(object *ole.IUnknown, method uintptr, args ...uintptr) error {
	table := (*[currentRectangle + 1]uintptr)(unsafe.Pointer(object.RawVTable))
	result, _, _ := syscall.SyscallN(table[method], append([]uintptr{uintptr(unsafe.Pointer(object))}, args...)...)
	if int32(uint32(result)) < 0 {
		return ole.NewError(result)
	}
	return nil
}

// confirm presses the button that starts a channel for certain audiences. It reports
// false while there is none: Chromium only describes its page once it was asked to.
func confirm(window uintptr) (bool, error) {
	x, y, err := findConfirm(window)
	if err != nil || x < 0 {
		return false, err
	}
	return true, click(window, x, y)
}

// findConfirm returns where the middle of the button is, as parts of the window, or -1.
func findConfirm(window uintptr) (x, y float64, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE: this thread was ready already.
	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		var code *ole.OleError
		if !errors.As(err, &code) || code.Code() != uintptr(windows.S_FALSE) {
			return -1, -1, err
		}
	}
	defer ole.CoUninitialize()
	automation, err := ole.CreateInstance(uiAutomation, iUIAutomation)
	if err != nil {
		return -1, -1, err
	}
	defer automation.Release()
	var page *ole.IUnknown
	if err := call(automation, elementFromHandle, window, uintptr(unsafe.Pointer(&page))); err != nil || page == nil {
		return -1, -1, err
	}
	defer page.Release()
	for _, name := range confirmNames {
		r, err := findNamed(automation, page, name)
		if err != nil {
			return -1, -1, err
		}
		if r.Right <= r.Left || r.Bottom <= r.Top {
			continue
		}
		var origin struct{ X, Y int32 }
		var client windows.Rect
		moved, _, _ := procClientToScreen.Call(window, uintptr(unsafe.Pointer(&origin)))
		sized, _, _ := procGetClientRect.Call(window, uintptr(unsafe.Pointer(&client)))
		if moved == 0 || sized == 0 || client.Right == 0 || client.Bottom == 0 {
			return -1, -1, errors.New("no window to click")
		}
		x = float64((r.Left+r.Right)/2-origin.X) / float64(client.Right)
		y = float64((r.Top+r.Bottom)/2-origin.Y) / float64(client.Bottom)
		if min(x, y) >= 0 && max(x, y) <= 1 {
			return x, y, nil
		}
	}
	return -1, -1, nil
}

// findNamed returns where the first element with that name is on the screen, or an
// empty place.
func findNamed(automation, page *ole.IUnknown, name string) (r windows.Rect, err error) {
	text := ole.SysAllocString(name)
	defer func() { _ = ole.SysFreeString(text) }()
	wanted := ole.NewVariant(ole.VT_BSTR, int64(uintptr(unsafe.Pointer(text))))
	var condition, found *ole.IUnknown
	// A VARIANT goes by its address, as anything larger than a register.
	if err := call(automation, createPropertyCondition, nameProperty, uintptr(unsafe.Pointer(&wanted)), uintptr(unsafe.Pointer(&condition))); err != nil {
		return r, err
	}
	defer condition.Release()
	if err := call(page, findFirst, scopeDescendants, uintptr(unsafe.Pointer(condition)), uintptr(unsafe.Pointer(&found))); err != nil || found == nil {
		return r, err
	}
	defer found.Release()
	return r, call(found, currentRectangle, uintptr(unsafe.Pointer(&r)))
}
