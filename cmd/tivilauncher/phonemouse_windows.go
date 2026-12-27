package main

import (
	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/phone"
)

// sendMouse moves the real mouse: tests replace it.
var sendMouse = keyboard.Mouse

// phoneMouse is the touch surface of a phone. Windows takes it as a mouse, which
// wakes the screen as one does.
func (l *Launcher) phoneMouse(m phone.Mouse) error {
	// A button that is down is released all the same.
	if l.updating() && (m.Button == "" || m.Down) {
		return errBusy
	}
	return sendMouse(keyboard.MouseEvent{
		X: int32(m.X), Y: int32(m.Y), Wheel: int32(m.Wheel), Tilt: int32(m.Tilt),
		Left: m.Button == "left", Right: m.Button == "right", Down: m.Down,
	})
}
