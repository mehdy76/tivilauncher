package main

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/winrt"
)

// As in session_windows.go, from windows.ui.composition.idl, windows.media.playback.idl,
// windows.media.core.idl, windows.foundation.idl and windows.ui.composition.interop.h.
var (
	iidCompositor        = windows.GUID{Data1: 0xb403ca50, Data2: 0x7f8c, Data3: 0x4e83, Data4: [8]byte{0x98, 0x5f, 0xcc, 0x45, 0x06, 0x00, 0x36, 0xd8}}
	iidCompositorDesktop = windows.GUID{Data1: 0x29e691fa, Data2: 0x4567, Data3: 0x4dca, Data4: [8]byte{0xb3, 0x19, 0xd0, 0xf2, 0x07, 0xeb, 0x68, 0x07}}
	iidTarget            = windows.GUID{Data1: 0xa1bea8ba, Data2: 0xd726, Data3: 0x4663, Data4: [8]byte{0x81, 0x29, 0x6b, 0x5e, 0x79, 0x27, 0xff, 0xa6}}
	iidVisual            = windows.GUID{Data1: 0x117e202d, Data2: 0xa859, Data3: 0x4c89, Data4: [8]byte{0x87, 0x3b, 0xc2, 0xaa, 0x56, 0x67, 0x88, 0xe3}}
	iidVisual2           = windows.GUID{Data1: 0x3052b611, Data2: 0x56c3, Data3: 0x4c3e, Data4: [8]byte{0x8b, 0xf3, 0xf6, 0xe1, 0xad, 0x47, 0x3f, 0x06}}
	iidBrush             = windows.GUID{Data1: 0xab0d7608, Data2: 0x30c0, Data3: 0x40e9, Data4: [8]byte{0xb5, 0x68, 0xb6, 0x0a, 0x6b, 0xd1, 0xfb, 0x46}}

	iidPlayer         = windows.GUID{Data1: 0x381a83cb, Data2: 0x6fff, Data3: 0x499b, Data4: [8]byte{0x8d, 0x64, 0x28, 0x85, 0xdf, 0xc1, 0x24, 0x9e}}
	iidPlayer3        = windows.GUID{Data1: 0xee0660da, Data2: 0x031b, Data3: 0x4feb, Data4: [8]byte{0xbd, 0x9b, 0x92, 0xe0, 0xa0, 0xa8, 0xd2, 0x99}}
	iidPlayer4        = windows.GUID{Data1: 0x80035db0, Data2: 0x7448, Data3: 0x4770, Data4: [8]byte{0xaf, 0xcf, 0x2a, 0x57, 0x45, 0x09, 0x14, 0xc5}}
	iidPlayerSource   = windows.GUID{Data1: 0x82449b9f, Data2: 0x7322, Data3: 0x4c0b, Data4: [8]byte{0xb0, 0x3b, 0x3e, 0x69, 0xa4, 0x82, 0x60, 0xc5}}
	iidPlaybackSource = windows.GUID{Data1: 0xef9dc2bc, Data2: 0x9317, Data3: 0x4696, Data4: [8]byte{0xb0, 0x51, 0x2b, 0xad, 0x64, 0x31, 0x77, 0xb5}}

	iidSourceStatics = windows.GUID{Data1: 0xf77d6fa4, Data2: 0x4652, Data3: 0x410e, Data4: [8]byte{0xb1, 0xd8, 0xe9, 0xa5, 0xe2, 0x45, 0xa4, 0x5c}}
	iidURIFactory    = windows.GUID{Data1: 0x44a9796f, Data2: 0x723e, Data3: 0x4fdf, Data4: [8]byte{0xa2, 0x18, 0x03, 0x3e, 0x75, 0xb0, 0xc0, 0x84}}
)

// Vtable slots.
const (
	slotDesktopTarget = 3 // ICompositorDesktopInterop, right after IUnknown

	slotCompositorSprite       = 22 // ICompositor
	slotCompositorSurfaceBrush = 24
	slotTargetSetRoot          = 7  // ICompositionTarget
	slotVisualSetRelativeSize  = 11 // IVisual2
	slotSpriteSetBrush         = 7  // ISpriteVisual

	slotPlayerPlay           = 45 // IMediaPlayer
	slotPlayerSetRealTime    = 13 // IMediaPlayer3
	slotPlayerCommands       = 17
	slotPlayerSetSurfaceSize = 6 // IMediaPlayer4
	slotPlayerSurface        = 7
	slotPlayerSetSource      = 7 // IMediaPlayerSource2
	slotSurfaceComposition   = 6 // IMediaPlayerSurface
	slotCommandsSetEnabled   = 7 // IMediaPlaybackCommandManager

	slotSourceFromURI = 13 // IMediaSourceStatics
	slotCreateURI     = 6  // IUriRuntimeClassFactory
)

const (
	wsPopup = 0x80000000

	wmClose = 0x0010
	wmWork  = 0x8000 // WM_APP

	swHide            = 0
	swShowNoActivate  = 4
	swpNoActivate     = 0x0010
	hwndBottom        = 1
	metricWidth       = 0
	metricHeight      = 1
	blackBrush        = 4
	threadCurrent     = 2 // DQTYPE_THREAD_CURRENT
	perMonitorAwareV2 = ^uintptr(3)
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	procRegister      = user32.NewProc("RegisterClassExW")
	procCreateWindow  = user32.NewProc("CreateWindowExW")
	procDefWindow     = user32.NewProc("DefWindowProcW")
	procShowWindow    = user32.NewProc("ShowWindow")
	procSetWindowPos  = user32.NewProc("SetWindowPos")
	procGetMetrics    = user32.NewProc("GetSystemMetrics")
	procGetMessage    = user32.NewProc("GetMessageW")
	procTranslate     = user32.NewProc("TranslateMessage")
	procDispatch      = user32.NewProc("DispatchMessageW")
	procPostMessage   = user32.NewProc("PostMessageW")
	procSetAwareness  = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetStock      = windows.NewLazySystemDLL("gdi32.dll").NewProc("GetStockObject")
	procNewDispatcher = windows.NewLazySystemDLL("coremessaging.dll").NewProc("CreateDispatcherQueueController")
)

// window shows one thing at a time. A thread of its own has it.
type window struct {
	handle     uintptr
	compositor *winrt.Object
	target     *winrt.Object
	work       chan func()
	// closed is called when the launcher closes the window.
	closed func()

	player *winrt.Object // of what shows, or nil; only for that thread
	visual *winrt.Object
}

// openWindow makes it, hidden.
func openWindow() (*window, error) {
	_, _, _ = procSetAwareness.Call(perMonitorAwareV2) // or Windows would stretch the picture
	w := &window{work: make(chan func(), 8), closed: func() {}}
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		err := winrt.InApartment(func() error {
			if err := w.create(); err != nil {
				return err
			}
			ready <- nil
			w.listen()
			return nil
		})
		if err != nil {
			ready <- err
		}
	}()
	return w, <-ready
}

func (w *window) create() error {
	// Composition does its work on this thread, from its queue of messages.
	options := struct{ size, thread, apartment uint32 }{12, threadCurrent, 0}
	var controller *winrt.Object // kept until the end
	// By value, which for a structure of 12 bytes means by address.
	r, _, _ := procNewDispatcher.Call(uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&controller)))
	if err := winrt.Check("CreateDispatcherQueueController", r); err != nil {
		return err
	}
	class, err := windows.UTF16PtrFromString("TiviLauncherMiracast")
	if err != nil {
		return err
	}
	title, err := windows.UTF16PtrFromString("Miracast")
	if err != nil {
		return err
	}
	black, _, _ := procGetStock.Call(blackBrush)
	definition := struct {
		size, style                        uint32
		procedure                          uintptr
		classExtra, windowExtra            int32
		instance, icon, cursor, background uintptr
		menu, name                         *uint16
		smallIcon                          uintptr
	}{procedure: windows.NewCallback(w.receive), background: black, name: class}
	definition.size = uint32(unsafe.Sizeof(definition))
	if atom, _, err := procRegister.Call(uintptr(unsafe.Pointer(&definition))); atom == 0 {
		return fmt.Errorf("RegisterClassEx: %w", err)
	}
	width, height := screenSize()
	w.handle, _, err = procCreateWindow.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		wsPopup, 0, 0, uintptr(width), uintptr(height), 0, 0, 0, 0)
	if w.handle == 0 {
		return fmt.Errorf("CreateWindowEx: %w", err)
	}
	if w.compositor, err = winrt.Activate("Windows.UI.Composition.Compositor", &iidCompositor); err != nil {
		return err
	}
	desktop, err := w.compositor.QueryInterface(&iidCompositorDesktop)
	if err != nil {
		return err
	}
	defer desktop.Release()
	var target *winrt.Object
	if err := desktop.Call("CreateDesktopWindowTarget", slotDesktopTarget, w.handle, 0, uintptr(unsafe.Pointer(&target))); err != nil {
		return err
	}
	defer target.Release()
	w.target, err = target.QueryInterface(&iidTarget)
	return err
}

func screenSize() (width, height int32) {
	x, _, _ := procGetMetrics.Call(metricWidth)
	y, _, _ := procGetMetrics.Call(metricHeight)
	return int32(x), int32(y)
}

func (w *window) receive(handle, message, wide, long uintptr) uintptr {
	switch uint32(message) {
	case wmClose:
		// The launcher waits for the window to go; the device may take longer.
		w.empty()
		go w.closed()
		return 0
	case wmWork:
		select {
		case do := <-w.work:
			do()
		default:
		}
		return 0
	}
	r, _, _ := procDefWindow.Call(handle, message, wide, long)
	return r
}

// listen handles the messages of the window, for as long as the program runs.
func (w *window) listen() {
	var message struct {
		window     uintptr
		id         uint32
		wide, long uintptr
		time       uint32
		x, y       int32
		_          uint32
	}
	for {
		if r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		_, _, _ = procTranslate.Call(uintptr(unsafe.Pointer(&message)))
		_, _, _ = procDispatch.Call(uintptr(unsafe.Pointer(&message)))
	}
}

// do runs f on the thread of the window, and waits.
func (w *window) do(f func() error) error {
	done := make(chan error, 1)
	w.work <- func() { done <- f() }
	if ok, _, err := procPostMessage.Call(w.handle, wmWork, 0, 0); ok == 0 {
		return fmt.Errorf("PostMessage: %w", err)
	}
	return <-done
}

// show plays a source in the window, which it shows below the others: the launcher then
// puts it where it goes.
func (w *window) show(source *winrt.Object) error {
	return w.do(func() error {
		w.empty()
		if err := w.play(source); err != nil {
			w.empty()
			return err
		}
		width, height := screenSize()
		_, _, _ = procSetWindowPos.Call(w.handle, hwndBottom, 0, 0, uintptr(width), uintptr(height), swpNoActivate)
		_, _, _ = procShowWindow.Call(w.handle, swShowNoActivate)
		return nil
	})
}

func (w *window) hide() {
	report(w.do(func() error { w.empty(); return nil }))
}

// empty hides the window and lets go of what it showed.
func (w *window) empty() {
	_, _, _ = procShowWindow.Call(w.handle, swHide)
	if w.visual != nil {
		report(w.target.Call("put_Root", slotTargetSetRoot, 0))
		w.visual.Release()
		w.visual = nil
	}
	if w.player != nil {
		report(closeObject(w.player))
		w.player.Release()
		w.player = nil
	}
}

func (w *window) play(source *winrt.Object) (err error) {
	if w.player, err = winrt.Activate("Windows.Media.Playback.MediaPlayer", &iidPlayer); err != nil {
		return err
	}
	if err := with(w.player, &iidPlayer3, func(player *winrt.Object) error {
		commands, err := player.GetObject("get_CommandManager", slotPlayerCommands)
		if err != nil {
			return err
		}
		defer commands.Release()
		// What a device sends live cannot be paused, nor its media keys be ours.
		if err := commands.Call("put_IsEnabled", slotCommandsSetEnabled, 0); err != nil {
			return err
		}
		return player.Call("put_RealTimePlayback", slotPlayerSetRealTime, 1)
	}); err != nil {
		return err
	}
	if err := with(w.player, &iidPlayer4, w.draw); err != nil {
		return err
	}
	if err := with(w.player, &iidPlayerSource, func(player *winrt.Object) error {
		return with(source, &iidPlaybackSource, func(source *winrt.Object) error {
			return player.Call("put_Source", slotPlayerSetSource, uintptr(unsafe.Pointer(source)))
		})
	}); err != nil {
		return err
	}
	return w.player.Call("Play", slotPlayerPlay)
}

// draw makes the picture of the player fill the window, whatever its size, without
// stretching it.
func (w *window) draw(player *winrt.Object) error {
	width, height := screenSize()
	if err := player.Call("SetSurfaceSize", slotPlayerSetSurfaceSize, pair(float32(width), float32(height))); err != nil {
		return err
	}
	var surface, composition, brush, sprite *winrt.Object
	if err := player.Call("GetSurface", slotPlayerSurface, uintptr(unsafe.Pointer(w.compositor)), uintptr(unsafe.Pointer(&surface))); err != nil {
		return err
	}
	defer surface.Release()
	composition, err := surface.GetObject("get_CompositionSurface", slotSurfaceComposition)
	if err != nil {
		return err
	}
	defer composition.Release()
	if err := w.compositor.Call("CreateSurfaceBrush", slotCompositorSurfaceBrush, uintptr(unsafe.Pointer(composition)), uintptr(unsafe.Pointer(&brush))); err != nil {
		return err
	}
	defer brush.Release()
	if sprite, err = w.compositor.GetObject("CreateSpriteVisual", slotCompositorSprite); err != nil {
		return err
	}
	defer sprite.Release()
	if err := with(brush, &iidBrush, func(brush *winrt.Object) error {
		return sprite.Call("put_Brush", slotSpriteSetBrush, uintptr(unsafe.Pointer(brush)))
	}); err != nil {
		return err
	}
	if err := with(sprite, &iidVisual2, func(visual *winrt.Object) error {
		return visual.Call("put_RelativeSizeAdjustment", slotVisualSetRelativeSize, pair(1, 1))
	}); err != nil {
		return err
	}
	if w.visual, err = sprite.QueryInterface(&iidVisual); err != nil {
		return err
	}
	return w.target.Call("put_Root", slotTargetSetRoot, uintptr(unsafe.Pointer(w.visual)))
}

// pair is a structure of two numbers, which Windows wants in one register.
func pair(x, y float32) uintptr {
	return uintptr(math.Float32bits(x)) | uintptr(math.Float32bits(y))<<32
}

// with calls f with another interface of an object.
func with(o *winrt.Object, iid *windows.GUID, f func(*winrt.Object) error) error {
	other, err := o.QueryInterface(iid)
	if err != nil {
		return err
	}
	defer other.Release()
	return f(other)
}

// sourceOf opens a video by its address, like file:///C:/film.mp4.
func sourceOf(address string) (*winrt.Object, error) {
	factory, err := winrt.Factory("Windows.Foundation.Uri", &iidURIFactory)
	if err != nil {
		return nil, err
	}
	defer factory.Release()
	text, err := winrt.NewString(address)
	if err != nil {
		return nil, err
	}
	defer winrt.DeleteString(text)
	var uri, source *winrt.Object
	if err := factory.Call("CreateUri", slotCreateURI, uintptr(text), uintptr(unsafe.Pointer(&uri))); err != nil {
		return nil, err
	}
	defer uri.Release()
	sources, err := winrt.Factory("Windows.Media.Core.MediaSource", &iidSourceStatics)
	if err != nil {
		return nil, err
	}
	defer sources.Release()
	err = sources.Call("CreateFromUri", slotSourceFromURI, uintptr(unsafe.Pointer(uri)), uintptr(unsafe.Pointer(&source)))
	return source, err
}

var reporting sync.Mutex

// report is for what cannot be helped. The launcher does not read it.
func report(err error) {
	if err == nil {
		return
	}
	reporting.Lock()
	defer reporting.Unlock()
	fmt.Fprintln(os.Stderr, "tivilauncher-miracast:", err)
}
