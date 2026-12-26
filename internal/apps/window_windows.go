package apps

import (
	"fmt"
	"math"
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
	swShowNA         = 8
	swHide           = 0

	gwlOwner   = ^uintptr(7)  // -8, GWLP_HWNDPARENT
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
	procSetProp           = user32.NewProc("SetPropW")
	procGetProp           = user32.NewProc("GetPropW")
	procIsWindow          = user32.NewProc("IsWindow")
)

// pictureProperty is where a window names the one that shows what it plays.
var pictureProperty = windows.StringToUTF16Ptr("TiviLauncher.Picture")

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

// Attach makes a window of this program part of another one, its owner: it stays
// above it, moves up and down with it, and is no application of its own.
func Attach(handle, owner uintptr) error {
	style, _, _ := procGetWindowLong.Call(handle, gwlStyle)
	extended, _, _ := procGetWindowLong.Call(handle, gwlExStyle)
	_, _, _ = procSetWindowLong.Call(handle, gwlStyle, wsPopup|wsClipSiblings|style&wsVisible)
	_, _, _ = procSetWindowLong.Call(handle, gwlExStyle, extended&^(wsExTaskbar|wsExFrames)|wsExToolWindow)
	_, _, _ = procSetWindowLong.Call(handle, gwlOwner, owner)
	return setPos(handle, hwndTop, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate|swpFrameChanged)
}

// Lay moves a window, without the focus, to a part of the rectangle of another one
// given as fractions, and right below a third one, 0 to leave its height as it is.
func Lay(handle, in, under uintptr, x, y, width, height float64) error {
	var r windows.Rect
	if ok, _, err := procGetWindowRect.Call(in, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return fmt.Errorf("GetWindowRect: %w", err)
	}
	flags := uintptr(swpNoActivate)
	if under == 0 {
		flags |= swpNoZOrder
	}
	return setPos(handle, under, part(r, x, y, width, height), flags)
}

// part rounds edges rather than sizes: neighbours touch.
func part(r windows.Rect, x, y, width, height float64) windows.Rect {
	w, h := float64(r.Right-r.Left), float64(r.Bottom-r.Top)
	at := func(from int32, v float64) int32 { return from + int32(math.Round(v)) }
	return windows.Rect{Left: at(r.Left, x*w), Top: at(r.Top, y*h), Right: at(r.Left, (x+width)*w), Bottom: at(r.Top, (y+height)*h)}
}

// Small reports whether a window is the small picture in a corner of its screen.
func Small(handle uintptr) bool {
	screen, err := screenOf(handle)
	var r windows.Rect
	ok, _, _ := procGetWindowRect.Call(handle, uintptr(unsafe.Pointer(&r)))
	return err == nil && ok != 0 && (r.Right-r.Left)*2 < screen.Right-screen.Left
}

// SetPicture names the window that shows what a window plays, for Picture.
func SetPicture(handle, picture uintptr) {
	_, _, _ = procSetProp.Call(handle, uintptr(unsafe.Pointer(pictureProperty)), picture)
}

// Picture returns the window to draw as the live picture of another one: itself,
// unless its program plays in a window attached to it.
func Picture(handle uintptr) uintptr {
	picture, _, _ := procGetProp.Call(handle, uintptr(unsafe.Pointer(pictureProperty)))
	if exists, _, _ := procIsWindow.Call(picture); exists == 0 {
		return handle
	}
	return picture
}

// Hide hides a window of this program without telling its page, which goes on drawing.
func Hide(handle uintptr) {
	_, _, _ = procShowWindow.Call(handle, swHide)
}

// ShowBehind shows a hidden window without the focus, at the height it had.
func ShowBehind(handle uintptr) {
	_, _, _ = procShowWindow.Call(handle, swShowNA)
}
