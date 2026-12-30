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
	wsOverlapped   = 0x00CF0000 // WS_OVERLAPPEDWINDOW: the title bar, the borders and their buttons

	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExNoRedirect  = 0x00200000 // WS_EX_NOREDIRECTIONBITMAP
	wsExTaskbar     = 0x00040000 // WS_EX_APPWINDOW
	wsExFrames      = 0x00020301 // all the edges

	wsExLayered = 0x00080000

	lwaAlpha = 2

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
	procRemoveProp        = user32.NewProc("RemovePropW")
	procSetLayered        = user32.NewProc("SetLayeredWindowAttributes")
)

// pictureProperties are where a window names those that show what it plays, the main
// one first.
var pictureProperties = [...]*uint16{
	windows.StringToUTF16Ptr("TiviLauncher.Picture"), windows.StringToUTF16Ptr("TiviLauncher.Picture2"),
	windows.StringToUTF16Ptr("TiviLauncher.Picture3"), windows.StringToUTF16Ptr("TiviLauncher.Picture4"),
}

var (
	// fadedProperty is on a window that Fade made transparent.
	fadedProperty = windows.StringToUTF16Ptr("TiviLauncher.Faded")
	// transparencyProperty is what SetTransparency tells a window, in percent.
	transparencyProperty = windows.StringToUTF16Ptr("TiviLauncher.Transparency")
	// restingProperty is what SetResting tells a window.
	restingProperty = windows.StringToUTF16Ptr("TiviLauncher.Resting")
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
	if p != Full && hung == 0 {
		// In full screen without the focus, Electron keeps drawing at its former size
		// unless it is asked first. It refuses, but follows the size imposed below.
		if err := setPos(handle, 0, want, swpNoActivate|swpNoZOrder); err != nil {
			return err
		}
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
	if p != Full {
		if err := putOnTop(handle); err != nil { // see OnTop
			return err
		}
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

// swpGame moves a game up or down, at its size and without the focus. It may be busy
// loading: this does not wait for it.
const swpGame = swpNoMove | swpNoSize | swpNoActivate | swpNoSendChanges | swpAsync

// lift puts a window above the others, but for those that stay above.
func (windowsSystem) lift(w window) error {
	if err := setPos(uintptr(w), hwndTopmost, windows.Rect{}, swpGame); err != nil {
		return err
	}
	return setPos(uintptr(w), hwndNoTopmost, windows.Rect{}, swpGame)
}

// sink puts a window below the others, even one that stayed above.
func (windowsSystem) sink(w window) error {
	return setPos(uintptr(w), hwndBottom, windows.Rect{}, swpGame)
}

func (windowsSystem) onTop(w window) error { return OnTop(uintptr(w)) }

// Strays reports whether a window left its place by itself: Electron goes back to full
// screen when it loses the focus.
func (windowsSystem) strays(w window, p Place) bool {
	screen, err := screenOf(uintptr(w))
	if err != nil {
		return false
	}
	want, err := inPlace(screen, p)
	return err == nil && !near(rect(uintptr(w)), want)
}

// rect is empty for a window that has gone.
func rect(handle uintptr) (r windows.Rect) {
	_, _, _ = procGetWindowRect.Call(handle, uintptr(unsafe.Pointer(&r)))
	return r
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

// Fade shows what is behind a window through it, by a percentage: at 100, nothing of the
// window can be seen, but its program still draws it. At 0, the window is as it was
// before: Windows draws a layered one more slowly, even opaque.
func Fade(handle uintptr, transparency int) error {
	faded, _, _ := procGetProp.Call(handle, uintptr(unsafe.Pointer(fadedProperty)))
	style, _, _ := procGetWindowLong.Call(handle, gwlExStyle)
	if transparency <= 0 {
		if faded == 0 {
			return nil
		}
		_, _, _ = procSetWindowLong.Call(handle, gwlExStyle, style&^wsExLayered)
		_, _, _ = procRemoveProp.Call(handle, uintptr(unsafe.Pointer(fadedProperty)))
		return nil
	}
	if style&wsExLayered == 0 {
		_, _, _ = procSetWindowLong.Call(handle, gwlExStyle, style|wsExLayered)
		_, _, _ = procSetProp.Call(handle, uintptr(unsafe.Pointer(fadedProperty)), 1)
	}
	if ok, _, err := procSetLayered.Call(handle, 0, alpha(transparency), lwaAlpha); ok == 0 {
		return fmt.Errorf("SetLayeredWindowAttributes: %w", err)
	}
	return nil
}

// alpha is the opacity that Windows wants, from 0 to 255.
func alpha(transparency int) uintptr {
	return uintptr(255 * (100 - min(max(transparency, 0), 100)) / 100)
}

// SetTransparency tells a window how transparent its small pictures must be, for a
// program that shows them in windows of its own. It reads it with Transparency.
func SetTransparency(handle uintptr, percent int) {
	_, _, _ = procSetProp.Call(handle, uintptr(unsafe.Pointer(transparencyProperty)), uintptr(percent))
}

// Transparency returns what SetTransparency last told a window.
func Transparency(handle uintptr) int {
	percent, _, _ := procGetProp.Call(handle, uintptr(unsafe.Pointer(transparencyProperty)))
	return int(percent)
}

// SetResting tells a window to pause all that it plays, or to go on. It is for our programs
// that show pages: Windows takes them all for the same one, and forgets what is paused for
// long. They read it with Resting.
func SetResting(handle uintptr, resting bool) {
	if resting {
		_, _, _ = procSetProp.Call(handle, uintptr(unsafe.Pointer(restingProperty)), 1)
	} else {
		_, _, _ = procRemoveProp.Call(handle, uintptr(unsafe.Pointer(restingProperty)))
	}
}

// Resting returns what SetResting last told a window.
func Resting(handle uintptr) bool {
	resting, _, _ := procGetProp.Call(handle, uintptr(unsafe.Pointer(restingProperty)))
	return resting != 0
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

// Under puts a window right below another one, without the focus. It is not asked
// first: Electron would go back to full screen.
func Under(handle, other uintptr) error {
	return setPos(handle, other, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate|swpNoSendChanges)
}

// OnTop puts a window above everything, without the focus. Windows first leaves it below
// those that were already above the ordinary ones, such as some games.
func OnTop(handle uintptr) error {
	if !Topmost(handle) {
		if err := putOnTop(handle); err != nil {
			return err
		}
	}
	return putOnTop(handle)
}

func putOnTop(handle uintptr) error {
	return setPos(handle, hwndTopmost, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate|swpNoSendChanges)
}

// KeepOnTop does the same, but only when another program hides the window: some games
// put theirs above everything, and Steam makes its own an ordinary one again.
func KeepOnTop(handle uintptr) error {
	if !hidden(handle) {
		return nil
	}
	return OnTop(handle)
}

// hidden reports whether a window of another program covers a whole window. This one,
// and those that let the mouse through, like the overlays of the graphics cards, do not count.
func hidden(handle uintptr) bool {
	var own uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(handle), &own); err != nil {
		return false
	}
	r := rect(handle)
	for _, w := range topLevelWindows() {
		if uintptr(w) == handle {
			return false
		}
		if !isMainWindow(w) || Minimised(uintptr(w)) {
			continue
		}
		style, _, _ := procGetWindowLong.Call(uintptr(w), gwlExStyle)
		over := rect(uintptr(w))
		if style&wsExTransparent != 0 || over.Left > r.Left || over.Top > r.Top || over.Right < r.Right || over.Bottom < r.Bottom {
			continue
		}
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(w, &pid); err == nil && pid != own && pid != windows.GetCurrentProcessId() {
			return true
		}
	}
	return false
}

// Bare takes away the title bar and the borders of a window, for it to fill the screen.
func Bare(handle uintptr) error {
	style, _, _ := procGetWindowLong.Call(handle, gwlStyle)
	_, _, _ = procSetWindowLong.Call(handle, gwlStyle, style&^wsOverlapped|wsPopup)
	screen, err := screenOf(handle)
	if err != nil {
		return err
	}
	return setPos(handle, hwndTop, screen, swpNoActivate|swpNoZOrder|swpFrameChanged)
}

// Minimised reports whether a window is reduced to its button, and has no picture.
func Minimised(handle uintptr) bool {
	iconic, _, _ := procIsIconic.Call(handle)
	return iconic != 0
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

// Fills reports whether a window covers its screen exactly.
func Fills(handle uintptr) bool {
	screen, err := screenOf(handle)
	return err == nil && near(rect(handle), screen)
}

// SetPicture names the window that shows the i-th thing that a window plays, for
// Picture, or 0 for none.
func SetPicture(handle uintptr, i int, picture uintptr) {
	_, _, _ = procSetProp.Call(handle, uintptr(unsafe.Pointer(pictureProperties[i])), picture)
}

// Picture returns the window to draw as the i-th live picture of another one: itself,
// unless its program plays in windows attached to it.
func Picture(handle uintptr, i int) uintptr {
	if i < 0 || i >= len(pictureProperties) {
		return handle
	}
	picture, _, _ := procGetProp.Call(handle, uintptr(unsafe.Pointer(pictureProperties[i])))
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
