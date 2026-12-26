package gamepad

import (
	"context"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetState = windows.NewLazySystemDLL("xinput1_4.dll").NewProc("XInputGetState")

// Watch reports what the controllers do until ctx ends, whichever window has
// the focus. The handler runs on a single goroutine of the watcher, one event at
// a time, and holds the reading up as long as it runs.
func Watch(ctx context.Context, handler func(Event)) (*Watcher, error) {
	if err := procGetState.Find(); err != nil {
		return nil, fmt.Errorf("XInputGetState: %w", err)
	}
	return watch(ctx, readSlot, handler), nil
}

// readSlot takes any failure for an empty slot.
func readSlot(slot int) (state, bool) {
	var s state
	result, _, _ := procGetState.Call(uintptr(slot), uintptr(unsafe.Pointer(&s)))
	return s, result == 0
}
