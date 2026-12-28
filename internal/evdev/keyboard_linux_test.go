package evdev

import (
	"slices"
	"testing"
	"unsafe"

	"tivilauncher/internal/remote"
)

func TestKeystroke(t *testing.T) {
	data, err := keystroke(remote.KeyF24, Pressed)
	if err != nil || len(data) != 2*eventSize {
		t.Fatal(len(data), err)
	}
	if e := parse(data); e != (Event{Type: TypeKey, Code: 194, Value: 1}) {
		t.Errorf("%+v", e)
	}
	if e := parse(data[eventSize:]); e != (Event{}) {
		t.Errorf("%+v", e)
	}
	if _, err := keystroke(remote.KeyNone, Pressed); err == nil {
		t.Error("sent no key")
	}
}

func TestKeyboardCodes(t *testing.T) {
	codes := keyboardCodes()
	for code := range uint16(31) {
		if !slices.Contains(codes, code+1) {
			t.Errorf("%d is missing: udev would not see a keyboard", code+1)
		}
	}
	for key, code := range keyCodes {
		if !slices.Contains(codes, code) {
			t.Errorf("%v is missing", key)
		}
	}
	if size := unsafe.Sizeof(setup{}); size != deviceSetup>>16&0x3FFF {
		t.Errorf("uinput_setup has %d bytes", size)
	}
}
