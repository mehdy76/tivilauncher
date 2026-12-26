package main

import (
	"errors"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmMouseMove  = 0x0200
	wmButtonDown = 0x0201
	wmButtonUp   = 0x0202
	leftButton   = 1
	clickTime    = 50 * time.Millisecond
	// webContent is the class of the window in which Chromium receives the mouse.
	webContent = "Chrome_RenderWidgetHostHWND"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	procPostMessage   = user32.NewProc("PostMessageW")
	procGetClientRect = user32.NewProc("GetClientRect")

	contentMu    sync.Mutex
	content      windows.HWND
	findCallback = sync.OnceValue(func() uintptr {
		return windows.NewCallback(func(w windows.HWND, _ uintptr) uintptr {
			var class [64]uint16
			if n, err := windows.GetClassName(w, &class[0], int32(len(class))); err == nil && windows.UTF16ToString(class[:n]) == webContent {
				content = w
				return 0
			}
			return 1
		})
	})
)

// click presses the left button at a place of our own page, from 0 to 1. The pointer
// of the user stays where it is.
func click(window uintptr, x, y float64) error {
	contentMu.Lock()
	content = 0
	windows.EnumChildWindows(windows.HWND(window), findCallback(), nil)
	target := content
	contentMu.Unlock()
	var r windows.Rect
	if ok, _, _ := procGetClientRect.Call(uintptr(target), uintptr(unsafe.Pointer(&r))); target == 0 || ok == 0 {
		return errors.New("no page to click")
	}
	place := uintptr(uint32(float64(r.Bottom)*y)<<16 | uint32(float64(r.Right)*x)&0xFFFF)
	for _, step := range []struct{ message, buttons uintptr }{{wmMouseMove, 0}, {wmButtonDown, leftButton}, {wmButtonUp, 0}} {
		if ok, _, err := procPostMessage.Call(uintptr(target), step.message, step.buttons, place); ok == 0 {
			return err
		}
		time.Sleep(clickTime)
	}
	return nil
}
