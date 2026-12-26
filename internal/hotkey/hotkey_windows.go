// Package hotkey receives global hotkeys, whichever window has the focus.
package hotkey

import (
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmHotkey    = 0x0312
	wmQuit      = 0x0012
	modNoRepeat = 0x4000
	pmNoRemove  = 0
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	procRegister   = user32.NewProc("RegisterHotKey")
	procUnregister = user32.NewProc("UnregisterHotKey")
	procGetMessage = user32.NewProc("GetMessageW")
	procPeek       = user32.NewProc("PeekMessageW")
	procPostThread = user32.NewProc("PostThreadMessageW")
)

// Mode tells what holding a key does.
type Mode uint32

const (
	Repeat Mode = 0
	Once   Mode = 0x4000 // MOD_NOREPEAT
)

type message struct {
	hwnd    uintptr
	id      uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	x, y    int32
	private uint32
}

// Listen calls handler with the virtual-key code of each hotkey pressed, on the
// listening thread: Windows then lets this process take the foreground. It
// fails if another program owns one of the keys.
func Listen(keys []uint32, mode Mode, handler func(key uint32)) (stop func(), err error) {
	ready := make(chan error, 1)
	done := make(chan struct{})
	var thread uint32
	go func() {
		// Never unlocked: the thread ends here, along with its hotkeys.
		runtime.LockOSThread()
		defer close(done)
		thread = windows.GetCurrentThreadId()
		var msg message
		_, _, _ = procPeek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmNoRemove) // creates the queue
		for i, key := range keys {
			if ok, _, err := procRegister.Call(0, uintptr(i+1), uintptr(mode), uintptr(key)); ok == 0 {
				ready <- fmt.Errorf("RegisterHotKey 0x%02X: %w", key, err)
				return
			}
			defer func() { _, _, _ = procUnregister.Call(0, uintptr(i+1)) }()
		}
		ready <- nil
		for {
			r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			if msg.id == wmHotkey && msg.wParam >= 1 && int(msg.wParam) <= len(keys) {
				handler(keys[msg.wParam-1])
			}
		}
	}()
	if err := <-ready; err != nil {
		<-done
		return nil, err
	}
	return sync.OnceFunc(func() {
		_, _, _ = procPostThread.Call(uintptr(thread), wmQuit, 0, 0)
		<-done
	}), nil
}
