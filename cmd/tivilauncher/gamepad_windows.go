package main

import (
	"context"
	"time"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/gamepad"
	"tivilauncher/internal/update"
)

// PadPress is a button of a controller, for the page.
type PadPress struct {
	Key    string `json:"key"` // as in KeyboardEvent.key
	Repeat bool   `json:"repeat"`
	Up     bool   `json:"up"` // released; only told for A, which can be held
}

// padKeys are the keys that buttons stand for. "Erase" and "Voice" are not real
// ones.
var padKeys = map[gamepad.Button]string{
	gamepad.Up: "ArrowUp", gamepad.Down: "ArrowDown", gamepad.Left: "ArrowLeft", gamepad.Right: "ArrowRight",
	gamepad.A: "Enter", gamepad.B: "Escape", gamepad.X: "Erase", gamepad.Y: "Voice",
}

// pad follows the buttons that work together.
type pad struct {
	view, menu bool
}

// Meanings of a press that are not for the page.
type padAction int

const (
	padNothing padAction = iota
	padKey
	padKeyUp
	padMenu
	padHome
)

// action tells what an event means. View and Menu held together are the Home
// button, everywhere: Windows keeps the Guide button for itself.
func (p *pad) action(e gamepad.Event) padAction {
	down := e.Kind == gamepad.Press
	switch e.Button {
	case gamepad.View, gamepad.Menu:
		if e.Kind == gamepad.Repeat {
			return padNothing
		}
		if e.Button == gamepad.View {
			p.view = down
		} else {
			p.menu = down
		}
		switch {
		case p.view && p.menu:
			return padHome
		case down && e.Button == gamepad.Menu:
			return padMenu
		}
	default:
		if padKeys[e.Button] != "" && (down || e.Kind == gamepad.Repeat) {
			return padKey
		}
		if e.Button == gamepad.A && e.Kind == gamepad.Release {
			return padKeyUp
		}
	}
	return padNothing
}

// watchPads lets controllers drive the home screen. An application in front reads
// them by itself, but for the way home.
func (l *Launcher) watchPads(ctx context.Context, press func(PadPress)) {
	var p pad
	_, err := gamepad.Watch(ctx, func(e gamepad.Event) {
		switch e.Kind {
		case gamepad.Connected, gamepad.Disconnected:
			l.log.Info("controllers", "connected", e.Controllers)
			return
		}
		action := p.action(e)
		if l.updating() || action == padNothing {
			return
		}
		// Windows does not count controllers as a sign of life.
		l.padAt.Store(time.Now().UnixNano())
		update.KeepAwake()
		if action == padHome {
			l.goHome()
			return
		}
		if !apps.InFront() {
			return
		}
		switch action {
		case padMenu:
			l.togglePower()
		case padKey, padKeyUp:
			press(PadPress{Key: padKeys[e.Button], Repeat: e.Kind == gamepad.Repeat, Up: action == padKeyUp})
		}
	})
	if err != nil {
		l.log.Warn("controllers will not work", "error", err)
	}
}
