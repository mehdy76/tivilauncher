package main

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows"

	"tivilauncher/internal/apps"
)

// pageLoaded is told once the page of a window has loaded.
var pageLoaded = events.Windows.WebViewNavigationCompleted

const (
	wsPopup        = 0x80000000
	wsVisible      = 0x10000000
	wsClipChildren = 0x02000000

	wsExToolWindow = 0x00000080 // or it would be an application of its own
	wsExNoActivate = 0x08000000 // the keyboard stays with the host

	blackBrush = 4
)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procRegister     = user32.NewProc("RegisterClassExW")
	procCreateWindow = user32.NewProc("CreateWindowExW")
	procDefWindow    = user32.NewProc("DefWindowProcW")
	procGetStock     = windows.NewLazySystemDLL("gdi32.dll").NewProc("GetStockObject")

	pictureClass = sync.OnceValues(func() (*uint16, error) {
		name, err := windows.UTF16PtrFromString("TiviLauncherVideoPicture")
		if err != nil {
			return nil, err
		}
		black, _, _ := procGetStock.Call(blackBrush)
		class := struct {
			size, style                        uint32
			procedure                          uintptr
			classExtra, windowExtra            int32
			instance, icon, cursor, background uintptr
			menu, name                         *uint16
			smallIcon                          uintptr
		}{procedure: procDefWindow.Addr(), background: black, name: name}
		class.size = uint32(unsafe.Sizeof(class))
		if atom, _, err := procRegister.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
			return nil, fmt.Errorf("RegisterClassEx: %w", err)
		}
		return name, nil
	})
)

// newPicture makes the plain window that mpv draws in, above its owner. It must be
// called on the thread that has the owner, which then looks after both.
func newPicture(owner uintptr) (uintptr, error) {
	class, err := pictureClass()
	if err != nil {
		return 0, err
	}
	window, _, err := procCreateWindow.Call(wsExToolWindow|wsExNoActivate, uintptr(unsafe.Pointer(class)), 0,
		wsPopup|wsVisible|wsClipChildren, 0, 0, 1, 1, owner, 0, 0, 0)
	if window == 0 {
		return 0, fmt.Errorf("CreateWindowEx: %w", err)
	}
	return window, nil
}

// tellPicture names the window to draw for the host, which is but black.
func tellPicture(host, picture uintptr) { apps.SetPicture(host, 0, picture) }

func layPicture(picture, host, under uintptr) error {
	return apps.Lay(picture, host, under, 0, 0, 1, 1)
}

// fadePicture shows what is behind through the picture, and not the black host.
func fadePicture(picture, host uintptr, transparency int, windowed bool) error {
	var err error
	if !windowed {
		hidden := 0
		if transparency > 0 {
			hidden = 100
		}
		err = apps.Fade(host, hidden)
	}
	return errors.Join(err, apps.Fade(picture, transparency))
}
