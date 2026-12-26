package keyboard

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/qpc"
	"tivilauncher/internal/remote"
)

const (
	whKeyboardLL = 13
	hcAction     = 0
	wmQuit       = 0x0012
	pmNoRemove   = 0

	// ghostQueue is far more than a person can type before the engine runs.
	ghostQueue = 256
)

var (
	procSetHook     = user32.NewProc("SetWindowsHookExW")
	procUnhook      = user32.NewProc("UnhookWindowsHookEx")
	procCallNext    = user32.NewProc("CallNextHookEx")
	procKeyState    = user32.NewProc("GetAsyncKeyState")
	procGetMessage  = user32.NewProc("GetMessageW")
	procPeekMessage = user32.NewProc("PeekMessageW")
	procPostThread  = user32.NewProc("PostThreadMessageW")
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	procGetModule   = kernel32.NewProc("GetModuleHandleW")
)

// GhostEvent is a swallowed keystroke awaiting a decision: drop or replay.
type GhostEvent struct {
	remote.GhostKey
	At time.Duration // qpc clock
}

type hookRecord struct {
	VK        uint32
	Scan      uint32
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

type message struct {
	hwnd    uintptr
	id      uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

// windows.NewCallback never frees its callbacks, so there is one per process,
// and therefore one hook at a time.
var (
	hookCallback = sync.OnceValue(func() uintptr { return windows.NewCallback(onKey) })
	activeHook   atomic.Pointer[Hook]
)

// Hook swallows the keystrokes that may be ghosts and reports them on Events.
type Hook struct {
	events   chan GhostEvent
	threadID uint32
	done     chan struct{}
	stopOnce sync.Once
}

// Install starts the hook on a thread of its own.
func Install() (*Hook, error) {
	h := &Hook{events: make(chan GhostEvent, ghostQueue), done: make(chan struct{})}
	if !activeHook.CompareAndSwap(nil, h) {
		return nil, errors.New("keyboard hook already installed")
	}
	ready := make(chan error, 1)
	go h.run(ready)
	if err := <-ready; err != nil {
		<-h.done
		return nil, err
	}
	return h, nil
}

// Events delivers swallowed keystrokes in order. It is never closed.
func (h *Hook) Events() <-chan GhostEvent { return h.events }

// Done is closed when the hook is removed.
func (h *Hook) Done() <-chan struct{} { return h.done }

// Close removes the hook and waits for its thread to finish.
func (h *Hook) Close() {
	h.stopOnce.Do(func() {
		_, _, _ = procPostThread.Call(uintptr(h.threadID), wmQuit, 0, 0)
	})
	<-h.done
}

func (h *Hook) run(ready chan<- error) {
	// Windows calls a low-level hook through the message loop of its thread.
	// Never unlocked, so that the thread ends here: a late WM_QUIT from Close
	// must not reach a thread that Go would reuse for another hook.
	runtime.LockOSThread()
	defer close(h.done)
	defer activeHook.Store(nil)

	h.threadID = windows.GetCurrentThreadId()
	var msg message
	// Creates the message queue, so that Close can post to it right away.
	_, _, _ = procPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmNoRemove)

	module, _, _ := procGetModule.Call(0)
	handle, _, err := procSetHook.Call(whKeyboardLL, hookCallback(), module, 0)
	if handle == 0 {
		ready <- fmt.Errorf("SetWindowsHookEx: %w", err)
		return
	}
	defer func() { _, _, _ = procUnhook.Call(handle) }()
	ready <- nil

	for {
		// 0 is WM_QUIT, -1 an error.
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
	}
}

func onKey(code int, wParam uintptr, record *hookRecord) uintptr {
	if code == hcAction && swallow(record) {
		return 1
	}
	r, _, _ := procCallNext.Call(0, uintptr(code), wParam, uintptr(unsafe.Pointer(record)))
	return r
}

func modifierHeld() bool {
	const shift, control, alt, leftWin, rightWin = 0x10, 0x11, 0x12, 0x5B, 0x5C
	for _, vk := range []uintptr{shift, control, alt, leftWin, rightWin} {
		if state, _, _ := procKeyState.Call(vk); state&0x8000 != 0 {
			return true
		}
	}
	return false
}

func swallow(record *hookRecord) (swallowed bool) {
	// A panic must not unwind through native frames; the key then goes through.
	defer func() {
		if recover() != nil {
			swallowed = false
		}
	}()
	ghost, ok := ghostCandidate(record.VK, record.Scan, record.Flags)
	h := activeHook.Load()
	if !ok || h == nil || passThrough(ghost.Down, modifierHeld()) {
		return false
	}
	select {
	case h.events <- GhostEvent{GhostKey: ghost, At: qpc.Now()}:
		return true
	default:
		// The engine is stuck: a stray key beats a dead keyboard.
		return false
	}
}
