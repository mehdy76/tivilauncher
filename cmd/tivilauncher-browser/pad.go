package main

import (
	"time"

	"tivilauncher/internal/gamepad"
)

// Keys that only controllers have, as frontend/src/input/pad.ts names them.
const (
	keyMenu        = "Menu"
	keyErase       = "Erase"
	keyPreviousTab = "PreviousTab"
	keyNextTab     = "NextTab"
	keyPageUp      = "PageUp"
	keyPageDown    = "PageDown"
	keyScrollUp    = "ScrollUp"
	keyScrollDown  = "ScrollDown"
	keyScrollLeft  = "ScrollLeft"
	keyScrollRight = "ScrollRight"
)

var padNames = map[gamepad.Button]string{
	gamepad.Up: "ArrowUp", gamepad.Down: "ArrowDown", gamepad.Left: "ArrowLeft", gamepad.Right: "ArrowRight",
	gamepad.A: keyEnter, gamepad.B: keyEscape, gamepad.X: keyErase, gamepad.Y: keyMenu,
	gamepad.LB: keyPreviousTab, gamepad.RB: keyNextTab, gamepad.LT: keyPageUp, gamepad.RT: keyPageDown,
	gamepad.ScrollUp: keyScrollUp, gamepad.ScrollDown: keyScrollDown, gamepad.ScrollLeft: keyScrollLeft, gamepad.ScrollRight: keyScrollRight,
}

// What the user may hold, as frontend/src/input/device.svelte.ts names it.
const (
	deviceRemote   = "remote"
	deviceKeyboard = "keyboard"
	devicePad      = "pad"
)

// scrollPixels is how far one step of the right stick goes.
const scrollPixels = 100

// echoTime is how close the same key from the controller and from the keyboard are one
// press: Steam, for one, turns buttons into keys.
const echoTime = 150 * time.Millisecond

// pad follows the buttons of the controllers that work together. View belongs to the
// launcher, with whatever is pressed while it is held.
type pad struct {
	view, menu bool
	held       map[string]bool
	last       map[string]time.Time // when the controller gave or released each key
}

// press tells the key that an event stands for, "" for none.
func (p *pad) press(e gamepad.Event) (name string, repeat, up bool) {
	up = e.Kind == gamepad.Release
	switch e.Button {
	case gamepad.View:
		p.view = !up
		p.menu = false
		return "", false, false
	case gamepad.Menu:
		// When released: it may be the start of View and Menu, which is Home.
		was := p.menu
		p.menu = e.Kind == gamepad.Press && !p.view
		if up && was {
			return keyMenu, false, false
		}
		return "", false, false
	}
	if p.view && !up {
		return "", false, false
	}
	return padNames[e.Button], e.Kind == gamepad.Repeat, up
}

// note remembers when a key came from the controller.
func (p *pad) note(name string, up bool, now time.Time) {
	if p.last == nil {
		p.last, p.held = make(map[string]time.Time), make(map[string]bool)
	}
	p.last[name], p.held[name] = now, !up && name != keyMenu // which comes once released
}

// echoes tells whether a key of the keyboard is one that the controller just gave.
func (p *pad) echoes(name string, now time.Time) bool {
	at, ok := p.last[name]
	return p.held[name] || ok && now.Sub(at) < echoTime
}

// controller is a button of a controller.
func (d *driver) controller(e gamepad.Event) {
	name, repeat, up := d.pad.press(e)
	if name == "" {
		return
	}
	d.pad.note(name, up, time.Now())
	if !up {
		d.overlay.use(devicePad)
	}
	if d.modal() || !d.shortcut(name, repeat, up) {
		d.key(name, repeat, up)
	}
}

// remote is a key of the remote or of a keyboard.
func (d *driver) remote(name string, repeat, up bool) {
	if d.pad.echoes(name, time.Now()) {
		return
	}
	if !up {
		d.overlay.use(d.keys)
	}
	d.key(name, repeat, up)
}

// keysFrom tells what the keys now come from, which may be known after the first one.
func (d *driver) keysFrom(device string) {
	d.keys = device
	if d.overlay.inUse() != devicePad {
		d.overlay.use(device)
	}
}

// shortcut does in the page what the remote has no button for. It is false for the
// other keys.
func (d *driver) shortcut(name string, repeat, up bool) bool {
	var across, down, pages float64
	switch name {
	case keyErase:
		return true
	case keyPreviousTab, keyNextTab:
		if up || repeat || d.fullScreen {
			return true
		}
		// B closes the browser when there is nothing before, but not this one.
		if _, _, back, forward := d.page.State(); name == keyPreviousTab && back {
			d.page.Back()
		} else if name == keyNextTab && forward {
			d.page.Forward()
		}
		return true
	case keyPageUp:
		pages = -1
	case keyPageDown:
		pages = 1
	case keyScrollUp:
		down = -scrollPixels
	case keyScrollDown:
		down = scrollPixels
	case keyScrollLeft:
		across = -scrollPixels
	case keyScrollRight:
		across = scrollPixels
	default:
		return false
	}
	if !up && !d.fullScreen {
		d.scroll(across, down, pages)
	}
	return true
}

// scroll turns the wheel in the middle of the page.
func (d *driver) scroll(across, down, pages float64) {
	var size struct{ Width, Height float64 }
	f, err := d.tools.main()
	if err == nil {
		err = d.tools.ask(f, "({width: innerWidth, height: innerHeight})", &size)
	}
	if err == nil {
		const kept = 0.15 // of the page before, for the eye to follow
		down += pages * size.Height * (1 - kept)
		err = d.tools.mouse("mouseWheel", size.Width/2, size.Height/2, d.page.Scale(), params{"deltaX": across, "deltaY": down})
	}
	d.warn("scroll", err)
}
