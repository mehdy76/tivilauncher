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

// Replayed marks, in dwExtraInfo, a key of a real keyboard that was held back and is
// given again. "TIVI" in ASCII.
const Replayed = 0x54495649

// Send injects one key transition into the foreground window. Never call it
// from the hook, nor holding a lock the hook may wait for: injecting runs hooks.
func Send(key remote.Key, down bool) error {
	return send(key, down, 0)
}

// Replay does the same for a key of a real keyboard: see Replayed.
func Replay(key remote.Key, down bool) error {
	return send(key, down, Replayed)
}

func send(key remote.Key, down bool, extra uintptr) error {
	in, err := newInput(key, down)
	if err != nil {
		return err
	}
	in.ExtraInfo = extra
	return inject(in)
}

// Again gives any key of a real keyboard back, as its hook described it.
func Again(code, scan uint32, extended, down bool) error {
	in := keyboardInput{Type: inputKeyboard, VK: uint16(code), Scan: uint16(scan), ExtraInfo: Replayed}
	if extended {
		in.Flags |= eventExtendedKey
	}
	if !down {
		in.Flags |= eventKeyUp
	}
	return inject(in)
}

func inject(in keyboardInput) error {
	sent, _, callErr := procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), inputStructureSize)
	if sent != 1 {
		return fmt.Errorf("SendInput %#x: %w", in.VK, callErr)
	}
	return nil
}
