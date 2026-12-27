package main

import (
	"errors"
	"sync"

	"golang.org/x/sys/windows"
)

const (
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmChar       = 0x0102
	wmSysKeyDown = 0x0104
	repeated     = 1 << 30
	vkF10        = 0x79
)

var (
	user32              = windows.NewLazySystemDLL("user32.dll")
	comctl32            = windows.NewLazySystemDLL("comctl32.dll")
	procSetFocus        = user32.NewProc("SetFocus")
	procGetClientRect   = user32.NewProc("GetClientRect")
	procGetDpiForWindow = user32.NewProc("GetDpiForWindow")
	procSetSubclass     = comctl32.NewProc("SetWindowSubclass")
	procDefSubclassProc = comctl32.NewProc("DefSubclassProc")
	subclassed          *screen // there is one window
	surrogate           uint16
	keyboardProc        = sync.OnceValue(func() uintptr { return windows.NewCallback(onMessage) })

	// The keys of the remote, and of a keyboard.
	keyNames = map[uintptr]string{
		0x25: "ArrowLeft", 0x26: "ArrowUp", 0x27: "ArrowRight", 0x28: "ArrowDown",
		0x0D: keyEnter, 0x1B: keyEscape, 0xA6: keyEscape /* VK_BROWSER_BACK */, 0x08: keyBackspace, 0x5D: keyMenu /* VK_APPS */, vkF10: keyMenu,
	}
)

func dpi(window uintptr) uint32 {
	value, _, _ := procGetDpiForWindow.Call(window)
	return uint32(value)
}

// listen gets the keys that a window receives.
func listen(window uintptr, s *screen) error {
	subclassed = s
	if ok, _, _ := procSetSubclass.Call(window, keyboardProc(), 1, 0); ok == 0 {
		return errors.New("the window gives no key")
	}
	return nil
}

func onMessage(window, message, w, l, _, _ uintptr) uintptr {
	d := subclassed.driver
	switch message {
	case wmKeyDown, wmKeyUp, wmSysKeyDown:
		name := keyNames[w]
		if name == "" || message == wmSysKeyDown && w != vkF10 {
			break
		}
		up, repeat := message == wmKeyUp, l&repeated != 0
		d.post(func() { d.remote(name, repeat && !up, up) })
		return 0
	case wmChar:
		if text := character(uint16(w)); text != "" {
			d.post(func() { d.char(text) })
		}
		return 0
	}
	result, _, _ := procDefSubclassProc.Call(window, message, w, l)
	return result
}

// character reads what is written, which may come in two halves.
func character(unit uint16) string {
	first := surrogate
	surrogate = 0
	switch {
	case unit < 0x20 || unit == 0x7F:
		return ""
	case unit >= 0xD800 && unit < 0xDC00:
		surrogate = unit
		return ""
	case unit >= 0xDC00 && unit < 0xE000:
		return windows.UTF16ToString([]uint16{first, unit})
	}
	return windows.UTF16ToString([]uint16{unit})
}
