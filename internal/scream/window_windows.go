package scream

import (
	"fmt"
	"image"
	"math/rand/v2"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	frame  = 16 * time.Millisecond
	height = 540 // of the picture, that Windows makes larger

	wsPopup = 0x80000000
	// Over everything, seen by neither the mouse, the keyboard nor Alt+Tab.
	wsExOverlay = 0x00080000 | 0x00000020 | 0x00000008 | 0x08000000 | 0x00000080 // LAYERED, TRANSPARENT, TOPMOST, NOACTIVATE, TOOLWINDOW

	swShowNoActivate = 4
	swpKeep          = 0x0001 | 0x0002 | 0x0010 // NOSIZE, NOMOVE, NOACTIVATE
	hwndTopmost      = ^uintptr(0)
	metricWidth      = 0
	metricHeight     = 1
	pmRemove         = 1
	lwaAlpha         = 2
	halftone         = 4
	sourceCopy       = 0x00CC0020
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procRegister     = user32.NewProc("RegisterClassExW")
	procCreateWindow = user32.NewProc("CreateWindowExW")
	procDestroy      = user32.NewProc("DestroyWindow")
	procDefWindow    = user32.NewProc("DefWindowProcW")
	procShowWindow   = user32.NewProc("ShowWindow")
	procSetWindowPos = user32.NewProc("SetWindowPos")
	procGetMetrics   = user32.NewProc("GetSystemMetrics")
	procPeekMessage  = user32.NewProc("PeekMessageW")
	procDispatch     = user32.NewProc("DispatchMessageW")
	procSetLayered   = user32.NewProc("SetLayeredWindowAttributes")
	procGetDC        = user32.NewProc("GetDC")
	procReleaseDC    = user32.NewProc("ReleaseDC")

	gdi32           = windows.NewLazySystemDLL("gdi32.dll")
	procStretchMode = gdi32.NewProc("SetStretchBltMode")
	procStretch     = gdi32.NewProc("StretchDIBits")
)

var className = sync.OnceValues(func() (*uint16, error) {
	name, err := windows.UTF16PtrFromString("TiviLauncherScream")
	if err != nil {
		return nil, err
	}
	definition := struct {
		size, style                        uint32
		procedure                          uintptr
		classExtra, windowExtra            int32
		instance, icon, cursor, background uintptr
		menu, name                         *uint16
		smallIcon                          uintptr
	}{procedure: procDefWindow.Addr(), name: name}
	definition.size = uint32(unsafe.Sizeof(definition))
	if atom, _, err := procRegister.Call(uintptr(unsafe.Pointer(&definition))); atom == 0 {
		return nil, fmt.Errorf("RegisterClassEx: %w", err)
	}
	return name, nil
})

// one at a time.
var showing sync.Mutex

// Show makes the monster jump, and returns once it is gone. It gives the shriek to play
// when the picture is ready. It does nothing while another one shows.
func Show(play func(shriek []byte)) error {
	if !showing.TryLock() {
		return nil
	}
	defer showing.Unlock()
	runtime.LockOSThread() // windows belong to a thread
	defer runtime.UnlockOSThread()
	class, err := className()
	if err != nil {
		return err
	}
	shriek, bent := Shriek(), pull(rand.Float64)
	wide, _, _ := procGetMetrics.Call(metricWidth)
	high, _, _ := procGetMetrics.Call(metricHeight)
	if wide == 0 || high == 0 {
		return fmt.Errorf("a screen of %d x %d", wide, high)
	}
	picture := image.NewRGBA(image.Rect(0, 0, max(1, int(wide)*height/int(high)), height))
	bent.draw(picture, 0) // makes the face, the first time

	handle, _, err := procCreateWindow.Call(wsExOverlay, uintptr(unsafe.Pointer(class)), 0, wsPopup, 0, 0, wide, high, 0, 0, 0, 0)
	if handle == 0 {
		return fmt.Errorf("CreateWindowEx: %w", err)
	}
	defer func() { _, _, _ = procDestroy.Call(handle) }()
	if err := fade(handle, 255); err != nil {
		return err
	}
	_, _, _ = procSetWindowPos.Call(handle, hwndTopmost, 0, 0, 0, 0, swpKeep)
	_, _, _ = procShowWindow.Call(handle, swShowNoActivate)
	dc, _, err := procGetDC.Call(handle)
	if dc == 0 {
		return fmt.Errorf("GetDC: %w", err)
	}
	defer func() { _, _, _ = procReleaseDC.Call(handle, dc) }()
	_, _, _ = procStretchMode.Call(dc, halftone)

	play(shriek)
	for start := time.Now(); ; {
		at := time.Since(start)
		if at >= lasts {
			return nil
		}
		bent.draw(picture, at)
		if err := put(dc, picture, wide, high); err != nil {
			return err
		}
		if left := lasts - at; left < fades {
			if err := fade(handle, uint8(255*left/fades)); err != nil {
				return err
			}
		}
		pump()
		time.Sleep(frame - min(frame, time.Since(start)-at))
	}
}

func fade(handle uintptr, opacity uint8) error {
	if ok, _, err := procSetLayered.Call(handle, 0, uintptr(opacity), lwaAlpha); ok == 0 {
		return fmt.Errorf("SetLayeredWindowAttributes: %w", err)
	}
	return nil
}

// put fills the screen with the picture.
func put(dc uintptr, picture *image.RGBA, wide, high uintptr) error {
	for i := 0; i < len(picture.Pix); i += 4 { // Windows wants blue first
		picture.Pix[i], picture.Pix[i+2] = picture.Pix[i+2], picture.Pix[i]
	}
	size := picture.Rect.Size()
	header := struct {
		size                       uint32
		width, height              int32
		planes, bits               uint16
		compression, bytes         uint32
		horizontal, vertical       int32
		coloursUsed, coloursNeeded uint32
	}{size: 40, width: int32(size.X), height: int32(-size.Y), planes: 1, bits: 32} // from the top
	if lines, _, err := procStretch.Call(dc, 0, 0, wide, high, 0, 0, uintptr(size.X), uintptr(size.Y),
		uintptr(unsafe.Pointer(&picture.Pix[0])), uintptr(unsafe.Pointer(&header)), 0, sourceCopy); lines == 0 {
		return fmt.Errorf("StretchDIBits: %w", err)
	}
	return nil
}

// pump answers Windows, which waits for every window when it has news for all.
func pump() {
	var message struct {
		window     uintptr
		id         uint32
		wide, long uintptr
		time       uint32
		x, y       int32
		_          uint32
	}
	for {
		if got, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0, pmRemove); got == 0 {
			return
		}
		_, _, _ = procDispatch.Call(uintptr(unsafe.Pointer(&message)))
	}
}
