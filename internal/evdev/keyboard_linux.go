package evdev

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/remote"
)

const (
	uinputPath = "/dev/uinput"

	// Requests of linux/uinput.h.
	deviceCreate = 0x5501     // UI_DEV_CREATE
	deviceSetup  = 0x405C5503 // UI_DEV_SETUP
	allowType    = 0x40045564 // UI_SET_EVBIT
	allowKey     = 0x40045565 // UI_SET_KEYBIT

	keyboardName = "TiviLauncher remote"
)

// setup is a struct uinput_setup.
type setup struct {
	id      ID
	name    [80]byte
	effects uint32
}

// Keyboard is a keyboard that only this program types on. It disappears, and its keys
// are released, when the program ends, even by a crash.
type Keyboard struct{ file *os.File }

// NewKeyboard makes a keyboard. X11 takes a moment to notice it.
func NewKeyboard() (*Keyboard, error) {
	fd, err := unix.Open(uinputPath, unix.O_WRONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		err = &os.PathError{Op: "open", Path: uinputPath, Err: err}
		if errors.Is(err, os.ErrPermission) {
			err = fmt.Errorf("%w: 70-tivilauncher.rules of udev is missing, or this is not the session in front", err)
		}
		return nil, err
	}
	k := &Keyboard{file: os.NewFile(uintptr(fd), uinputPath)}
	if err := k.create(); err != nil {
		k.Close()
		return nil, fmt.Errorf("make a keyboard: %w", err)
	}
	return k, nil
}

func (k *Keyboard) create() error {
	if err := control(k.file, allowType, TypeKey); err != nil {
		return err
	}
	for _, code := range keyboardCodes() {
		if err := control(k.file, allowKey, uintptr(code)); err != nil {
			return err
		}
	}
	s := setup{id: ID{Bus: BusVirtual, Version: 1}}
	copy(s.name[:], keyboardName)
	if err := control(k.file, deviceSetup, uintptr(unsafe.Pointer(&s))); err != nil {
		return err
	}
	return control(k.file, deviceCreate, 0)
}

// keyboardCodes are the keys that are sent, and those that udev wants to see to call
// it a keyboard: the first 31.
func keyboardCodes() []uint16 {
	var codes []uint16
	for code := uint16(1); code < 32; code++ {
		codes = append(codes, code)
	}
	for _, code := range keyCodes {
		if code >= 32 {
			codes = append(codes, code)
		}
	}
	return codes
}

// IsOurs recognises a Keyboard, of any program of TiviLauncher.
func (i Info) IsOurs() bool { return i.ID.Bus == BusVirtual && i.Name == keyboardName }

// Send presses, repeats or releases a key. X11 ignores a repeat: it makes its own for
// a key that is held, at the pace set for the session.
func (k *Keyboard) Send(key remote.Key, value int32) error {
	data, err := keystroke(key, value)
	if err != nil {
		return err
	}
	_, err = k.file.Write(data)
	return err
}

func keystroke(key remote.Key, value int32) ([]byte, error) {
	code, ok := KeyCode(key)
	if !ok {
		return nil, fmt.Errorf("no key of Linux for %v", key)
	}
	return AppendFrame(nil, Event{Type: TypeKey, Code: code, Value: value}), nil // the kernel sets the time
}

// Close removes the keyboard.
func (k *Keyboard) Close() { _ = k.file.Close() }
