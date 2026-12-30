package shortcuts

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/keyboard"
)

const (
	whKeyboard = 13 // WH_KEYBOARD_LL
	whMouse    = 14 // WH_MOUSE_LL

	wmQuit       = 0x0012
	wmTimer      = 0x0113
	wmKeyDown    = 0x0100
	wmSysKeyDown = 0x0104
	wmMiddleDown = 0x0207
	wmMiddleUp   = 0x0208
	wmSideDown   = 0x020B
	wmSideUp     = 0x020C

	flagExtended      = 0x01 // of a key
	flagInjected      = 0x10
	flagMouseInjected = 0x01
	firstSide         = 1 // XBUTTON1

	tick      = 100 // milliseconds
	frontPoll = 200 * time.Millisecond
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	procSetHook    = user32.NewProc("SetWindowsHookExW")
	procUnhook     = user32.NewProc("UnhookWindowsHookEx")
	procNext       = user32.NewProc("CallNextHookEx")
	procState      = user32.NewProc("GetAsyncKeyState")
	procCursor     = user32.NewProc("GetCursorPos")
	procSetTimer   = user32.NewProc("SetTimer")
	procGet        = user32.NewProc("GetMessageW")
	procDispatch   = user32.NewProc("DispatchMessageW")
	procPostThread = user32.NewProc("PostThreadMessageW")
	procModule     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")

	// This one gives the pointer back by itself if the launcher ends without doing it.
	magnification = windows.NewLazySystemDLL("magnification.dll")
	procMagStart  = magnification.NewProc("MagInitialize")
	procMagStop   = magnification.NewProc("MagUninitialize")
	procMagCursor = magnification.NewProc("MagShowSystemCursor")
)

type keyRecord struct {
	code, scan, flags, time uint32
	extra                   uintptr
}

type mouseRecord struct {
	x, y              int32
	data, flags, time uint32
	extra             uintptr
}

type message struct {
	window     uintptr
	id         uint32
	wide, long uintptr
	time       uint32
	x, y       int32
	private    uint32
}

// watcher belongs to one thread, but for its atomic fields.
type watcher struct {
	presses     *presses
	enabled     func() bool
	front       atomic.Int32
	keys, mouse uintptr // hooks, 0 without one
	pointer     pointer
	hidden      bool
}

// The callbacks of Windows are never freed: there is one of each, for one watcher.
var active atomic.Pointer[watcher]

// Watch calls do for each shortcut, until ctx ends. front says what has the keyboard, and
// enabled whether the shortcuts are on; the pointer hides in both cases.
func Watch(ctx context.Context, front func() Front, enabled func() bool, do func(Action)) error {
	// Injecting runs the hooks: never from there.
	given := make(chan []stroke, 64)
	w := &watcher{enabled: enabled, presses: newPresses(do, func(keys ...stroke) {
		select {
		case given <- keys:
		default: // nobody types that fast
		}
	})}
	if !active.CompareAndSwap(nil, w) {
		return errors.New("already watching")
	}
	ready := make(chan error, 1)
	go w.run(ctx, ready)
	if err := <-ready; err != nil {
		return err
	}
	go func() {
		for {
			select {
			case keys := <-given:
				for _, k := range keys {
					_ = keyboard.Again(k.code, k.scan, k.extended, k.down)
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	// Not in the hooks, which every key waits for.
	go func() {
		ticker := time.NewTicker(frontPoll)
		defer ticker.Stop()
		for ctx.Err() == nil {
			w.front.Store(int32(front()))
			select {
			case <-ticker.C:
			case <-ctx.Done():
			}
		}
	}()
	return nil
}

func (w *watcher) run(ctx context.Context, ready chan<- error) {
	runtime.LockOSThread() // never unlocked: the thread ends with its hooks
	defer active.Store(nil)
	if timer, _, err := procSetTimer.Call(0, 0, tick, 0); timer == 0 {
		ready <- fmt.Errorf("SetTimer: %w", err)
		return
	}
	magnified, _, _ := procMagStart.Call()
	thread := windows.GetCurrentThreadId()
	defer context.AfterFunc(ctx, func() { _, _, _ = procPostThread.Call(uintptr(thread), wmQuit, 0, 0) })()
	ready <- nil
	defer func() {
		w.hook(false, false)
		if magnified != 0 {
			w.show(true)
			_, _, _ = procMagStop.Call()
		}
	}()
	var m message
	for {
		if r, _, _ := procGet.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		if m.id != wmTimer {
			_, _, _ = procDispatch.Call(uintptr(unsafe.Pointer(&m)))
			continue
		}
		front := Front(w.front.Load())
		// Without any reason to listen, nothing slows the keys and the mouse down.
		on := front != Elsewhere && w.enabled()
		w.hook(on, on && front != Game)
		if magnified != 0 {
			var at struct{ x, y int32 }
			if ok, _, _ := procCursor.Call(uintptr(unsafe.Pointer(&at))); ok != 0 {
				w.show(w.pointer.shows(at.x, at.y, pressed(0x01, 0x02, middle), front, time.Now()))
			}
		}
	}
}

func (w *watcher) show(shows bool) {
	if w.hidden != shows {
		return
	}
	show := uintptr(0)
	if shows {
		show = 1
	}
	if ok, _, _ := procMagCursor.Call(show); ok != 0 {
		w.hidden = !shows
	}
}

func (w *watcher) hook(keys, mouse bool) {
	set := func(hook *uintptr, wanted bool, kind uintptr, callback uintptr) {
		switch {
		case wanted && *hook == 0:
			module, _, _ := procModule.Call(0)
			*hook, _, _ = procSetHook.Call(kind, callback, module, 0) // tried again at the next tick
		case !wanted && *hook != 0:
			_, _, _ = procUnhook.Call(*hook)
			*hook = 0
		}
	}
	set(&w.keys, keys, whKeyboard, onKeyCallback)
	set(&w.mouse, mouse, whMouse, onMouseCallback)
}

var (
	onKeyCallback   = windows.NewCallback(onKey)
	onMouseCallback = windows.NewCallback(onMouse)
)

func onKey(code int, kind uintptr, record *keyRecord) uintptr {
	if w := active.Load(); code == 0 && w != nil && record.flags&flagInjected == 0 {
		k := stroke{code: record.code, scan: record.scan, extended: record.flags&flagExtended != 0, down: kind == wmKeyDown || kind == wmSysKeyDown}
		front := Front(w.front.Load())
		// Shift, Ctrl, Alt and Windows make another shortcut of it, for the application. The
		// same key without its flag is on the numeric pad.
		if k.down && (pressed(0x10, 0x11, 0x12, 0x5B, 0x5C) || k.code == vkHome && !k.extended) {
			front = Elsewhere
		}
		if w.presses.key(k, front) {
			return 1
		}
	}
	r, _, _ := procNext.Call(0, uintptr(code), kind, uintptr(unsafe.Pointer(record)))
	return r
}

func onMouse(code int, kind uintptr, record *mouseRecord) uintptr {
	if w := active.Load(); code == 0 && w != nil && record.flags&flagMouseInjected == 0 {
		button := uint32(0)
		switch {
		case kind == wmMiddleDown || kind == wmMiddleUp:
			button = middle
		case (kind == wmSideDown || kind == wmSideUp) && record.data>>16 == firstSide:
			button = side
		}
		if button != 0 {
			down := kind == wmMiddleDown || kind == wmSideDown
			if w.presses.key(stroke{code: button, down: down}, Front(w.front.Load())) {
				return 1
			}
		}
	}
	r, _, _ := procNext.Call(0, uintptr(code), kind, uintptr(unsafe.Pointer(record)))
	return r
}

// pressed reports whether one of these keys, or of these buttons, is down.
func pressed(keys ...uintptr) bool {
	for _, key := range keys {
		if state, _, _ := procState.Call(key); state&0x8000 != 0 {
			return true
		}
	}
	return false
}
