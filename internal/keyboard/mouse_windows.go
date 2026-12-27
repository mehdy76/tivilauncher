package keyboard

import (
	"fmt"
	"unsafe"
)

const (
	inputMouse = 0

	mouseMove      = 0x0001
	mouseLeftDown  = 0x0002
	mouseLeftUp    = 0x0004
	mouseRightDown = 0x0008
	mouseRightUp   = 0x0010
	mouseWheel     = 0x0800
	mouseTilt      = 0x1000

	swappedButtons = 23 // SM_SWAPBUTTON
)

var procGetSystemMetrics = user32.NewProc("GetSystemMetrics")

type mouseInput struct {
	Type      uint32
	_         uint32
	X, Y      int32
	Data      uint32
	Flags     uint32
	Time      uint32
	_         uint32
	ExtraInfo uintptr
}

// MouseEvent is a move from where the pointer is, a turn of the wheel, or a button.
type MouseEvent struct {
	X, Y int32
	// Wheel turns up when positive, Tilt to the right: 120 is a notch.
	Wheel, Tilt int32
	// Left is the main button, whichever side it is on.
	Left, Right, Down bool
}

func mouseInputs(e MouseEvent, swapped bool) []mouseInput {
	var inputs []mouseInput
	add := func(flags uint32, x, y, data int32) {
		inputs = append(inputs, mouseInput{Type: inputMouse, X: x, Y: y, Data: uint32(data), Flags: flags})
	}
	if e.X != 0 || e.Y != 0 {
		add(mouseMove, e.X, e.Y, 0)
	}
	if e.Wheel != 0 {
		add(mouseWheel, 0, 0, e.Wheel)
	}
	if e.Tilt != 0 {
		add(mouseTilt, 0, 0, e.Tilt)
	}
	if e.Left || e.Right {
		// Windows swaps what is injected too.
		right := e.Right != swapped
		flags := map[[2]bool]uint32{
			{false, true}: mouseLeftDown, {false, false}: mouseLeftUp,
			{true, true}: mouseRightDown, {true, false}: mouseRightUp,
		}
		add(flags[[2]bool{right, e.Down}], 0, 0, 0)
	}
	return inputs
}

// Mouse injects what a mouse would do. A window that runs as administrator does
// not take it.
func Mouse(e MouseEvent) error {
	swapped, _, _ := procGetSystemMetrics.Call(swappedButtons)
	inputs := mouseInputs(e, swapped != 0)
	if len(inputs) == 0 {
		return nil
	}
	sent, _, err := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), inputStructureSize)
	if int(sent) != len(inputs) {
		return fmt.Errorf("SendInput, %d of %d: %w", sent, len(inputs), err)
	}
	return nil
}
