package keyboard

import (
	"errors"
	"fmt"
	"unicode/utf16"
	"unsafe"
)

const (
	eventUnicode = 0x0004
	shiftKey     = 0x10
	shiftScan    = 0x2A
)

var (
	procVkKeyScan     = user32.NewProc("VkKeyScanExW")
	procMapVirtualKey = user32.NewProc("MapVirtualKeyExW")
	procGetLayout     = user32.NewProc("GetKeyboardLayout")
	procForeground    = user32.NewProc("GetForegroundWindow")
	procWindowThread  = user32.NewProc("GetWindowThreadProcessId")
)

// Type writes text into the foreground window. Characters that its keyboard
// layout has are typed as keys, since some applications only look at these.
func Type(text string) error {
	window, _, _ := procForeground.Call()
	thread, _, _ := procWindowThread.Call(window, 0)
	layout, _, _ := procGetLayout.Call(thread)
	var inputs []keyboardInput
	for _, r := range text {
		if r < ' ' || r == 0x7F {
			return errors.New("control characters cannot be typed")
		}
		for _, unit := range utf16.Encode([]rune{r}) {
			inputs = append(inputs, character(unit, layout)...)
		}
	}
	for i := range inputs {
		inputs[i].Type = inputKeyboard
	}
	if len(inputs) == 0 {
		return nil
	}
	sent, _, err := procSendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), inputStructureSize)
	if int(sent) != len(inputs) {
		return fmt.Errorf("SendInput, %d of %d: %w", sent, len(inputs), err)
	}
	return nil
}

func character(unit uint16, layout uintptr) []keyboardInput {
	found, _, _ := procVkKeyScan.Call(uintptr(unit), layout)
	vk, modifiers := uint16(found&0xFF), found>>8&0xFF
	if int16(found) == -1 || modifiers > 1 { // absent, or with more than Shift
		return []keyboardInput{{Scan: unit, Flags: eventUnicode}, {Scan: unit, Flags: eventUnicode | eventKeyUp}}
	}
	scan, _, _ := procMapVirtualKey.Call(uintptr(vk), 0, layout)
	press := []keyboardInput{{VK: vk, Scan: uint16(scan)}, {VK: vk, Scan: uint16(scan), Flags: eventKeyUp}}
	if modifiers == 0 {
		return press
	}
	return []keyboardInput{{VK: shiftKey, Scan: shiftScan}, press[0], press[1], {VK: shiftKey, Scan: shiftScan, Flags: eventKeyUp}}
}
