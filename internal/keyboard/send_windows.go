package keyboard

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/remote"
)

const (
	inputKeyboard      = 1
	eventExtendedKey   = 0x0001
	eventKeyUp         = 0x0002
	inputStructureSize = 40
)

type keyboardInput struct {
	Type      uint32
	_         uint32
	VK        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	_         uint32
	ExtraInfo uintptr
	_         [8]byte // INPUT is a union sized for MOUSEINPUT
}

var (
	user32        = windows.NewLazySystemDLL("user32.dll")
	procSendInput = user32.NewProc("SendInput")
)

func newInput(key remote.Key, down bool) (keyboardInput, error) {
	physical, ok := physicalKeys[key]
	if !ok {
		return keyboardInput{}, fmt.Errorf("no scan code for key %v", key)
	}
	in := keyboardInput{Type: inputKeyboard, VK: uint16(key), Scan: physical.scan}
	if physical.extended {
		in.Flags |= eventExtendedKey
	}
	if !down {
		in.Flags |= eventKeyUp
	}
	return in, nil
}

// Send injects one key transition into the foreground window. Never call it
// from the hook, nor holding a lock the hook may wait for: injecting runs hooks.
func Send(key remote.Key, down bool) error {
	in, err := newInput(key, down)
	if err != nil {
		return err
	}
	sent, _, callErr := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), inputStructureSize)
	if sent != 1 {
		return fmt.Errorf("SendInput %v: %w", key, callErr)
	}
	return nil
}
