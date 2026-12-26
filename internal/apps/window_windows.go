package apps

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	monitorNearest = 2

	hwndTop       = 0
	hwndBottom    = 1
	hwndTopmost   = ^uintptr(0)     // -1
	hwndNoTopmost = ^uintptr(0) - 1 // -2

	swpNoSize        = 0x0001
	swpNoMove        = 0x0002
	swpNoZOrder      = 0x0004
	swpNoActivate    = 0x0010
	swpFrameChanged  = 0x0020
	swpNoSendChanges = 0x0400 // SWP_NOSENDCHANGING
	swpAsync         = 0x4000

	swShowNoActivate = 4

	gwlStyle   = ^uintptr(15) // -16
	gwlExStyle = ^uintptr(19) // -20

	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsClipSiblings = 0x04000000

	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExNoRedirect = 0x00200000 // WS_EX_NOREDIRECTIONBITMAP
	wsExTaskbar    = 0x00040000 // WS_EX_APPWINDOW
	wsExFrames     = 0x00020301 // all the edges

	placeTolerance = 2 // pixels
)

var (
	procSetWindowPos      = user32.NewProc("SetWindowPos")
	procMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfo    = user32.NewProc("GetMonitorInfoW")
	procIsHung            = user32.NewProc("IsHungAppWindow")
	procGetWindowLong     = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLong     = user32.NewProc("SetWindowLongPtrW")
)

// screenOf returns the rectangle of the monitor that shows most of a window.
func screenOf(handle uintptr) (windows.Rect, error) {
	monitor, _, _ := procMonitorFromWindow.Call(handle, monitorNearest)
	info := struct {
		size          uint32
		monitor, work windows.Rect
		flags         uint32
	}{}
	info.size = uint32(unsafe.Sizeof(info))
	if ok, _, err := procGetMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return windows.Rect{}, fmt.Errorf("GetMonitorInfo: %w", err)
	}
	return info.monitor, nil
}

func setPos(handle, after uintptr, r windows.Rect, flags uintptr) error {
	if ok, _, err := procSetWindowPos.Call(handle, after, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), flags); ok == 0 {
		return fmt.Errorf("SetWindowPos: %w", err)
	}
	return nil
}

// Cover makes a borderless window fill its screen exactly. Windows only hides
// the taskbar behind such a window, and Wails centres it on the area left free
// by the taskbar, which shifts it.
func Cover(handle uintptr) error {
	screen, err := screenOf(handle)
	if err != nil {
		return err
	}
	return setPos(handle, hwndTop, screen, swpNoActivate|swpNoZOrder)
}

// inPlace returns where a window goes on a screen: a corner is a third of its
// width, 5 % away from its edges.
func inPlace(screen windows.Rect, p Place) (windows.Rect, error) {
	w, h := screen.Right-screen.Left, screen.Bottom-screen.Top
	width := w / 3
	height := width * 9 / 16
	left, right := screen.Left+w/20, screen.Right-w/20-width
	top, bottom := screen.Top+h/20, screen.Bottom-h/20-height
	at := func(x, y int32) (windows.Rect, error) {
		return windows.Rect{Left: x, Top: y, Right: x + width, Bottom: y + height}, nil
	}
	switch p {
	case Full:
		return screen, nil
	case TopLeft:
		return at(left, top)
	case TopRight:
		return at(right, top)
	case BottomLeft:
		return at(left, bottom)
	case BottomRight:
		return at(right, bottom)
	}
	return windows.Rect{}, fmt.Errorf("unknown place %q", p)
}

func (windowsSystem) place(w window, p Place) error {
	handle := uintptr(w)
	screen, err := screenOf(handle)
	if err != nil {
		return err
	}
	want, err := inPlace(screen, p)
	if err != nil {
		return err
	}
	// Not asking the application first: in full screen, Electron refuses any
	// other size.
	flags := uintptr(swpNoActivate | swpFrameChanged | swpNoSendChanges)
	hung, _, _ := procIsHung.Call(handle)
	if hung != 0 {
		flags |= swpAsync // do not hang with it
	} else if iconic, _, _ := procIsIconic.Call(handle); iconic != 0 {
		_, _, _ = procShowWindow.Call(handle, swShowNoActivate)
	}
	// Going through topmost is the only way to pass the window that has the
	// focus: Windows leaves HWND_TOP behind it.
	err = setPos(handle, hwndTopmost, want, flags)
	if err == nil && p == Full {
		err = setPos(handle, hwndNoTopmost, windows.Rect{}, flags&^swpFrameChanged|swpNoMove|swpNoSize)
	}
	if err != nil || hung != 0 {
		return err
	}
	var got windows.Rect
	if ok, _, err := procGetWindowRect.Call(handle, uintptr(unsafe.Pointer(&got))); ok == 0 {
		return fmt.Errorf("GetWindowRect: %w", err)
	}
	if !near(got, want) {
		return fmt.Errorf("the application stays at %v instead of %v", got, want)
	}
	return nil
}

func near(a, b windows.Rect) bool {
	for _, d := range []int32{a.Left - b.Left, a.Top - b.Top, a.Right - b.Right, a.Bottom - b.Bottom} {
		if max(d, -d) > placeTolerance {
			return false
		}
	}
	return true
}

// Topmost reports whether a window stays above the others, as in a corner.
func Topmost(handle uintptr) bool {
	style, _, _ := procGetWindowLong.Call(handle, gwlExStyle)
	return style&wsExTopmost != 0
}

// Overlay prepares a window of this program to be shown transparent above the
// applications. Without the caption that Wails leaves, and as a tool window, it
// does not make the applications below stop drawing.
func Overlay(handle uintptr) error {
	style, _, _ := procGetWindowLong.Call(handle, gwlStyle)
	extended, _, _ := procGetWindowLong.Call(handle, gwlExStyle)
	_, _, _ = procSetWindowLong.Call(handle, gwlStyle, wsPopup|wsClipSiblings|style&wsVisible)
	_, _, _ = procSetWindowLong.Call(handle, gwlExStyle, extended&^(wsExTaskbar|wsExFrames)|wsExToolWindow|wsExNoRedirect)
	return setPos(handle, hwndTop, windows.Rect{}, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
}

// Raise puts a window over the whole screen, above everything, with the focus.
func Raise(handle uintptr) error {
	screen, err := screenOf(handle)
	if err != nil {
		return err
	}
	if err := setPos(handle, hwndTopmost, screen, swpNoActivate); err != nil {
		return err
	}
	return Focus(handle)
}

// Lower puts a window below all the others. It keeps the focus if it had it.
func Lower(handle uintptr) error {
	return setPos(handle, hwndBottom, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate)
}

// Under puts a window right below another one, without the focus.
func Under(handle, other uintptr) error {
	return setPos(handle, other, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate)
}

// OnTop puts a window above everything, without the focus.
func OnTop(handle uintptr) error {
	return setPos(handle, hwndTopmost, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate)
}
