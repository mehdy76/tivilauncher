package main

import (
	"context"
	"slices"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/gamepad"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/update"
	"tivilauncher/internal/volume"
)

// PadPress is a button of a controller, for the page.
type PadPress struct {
	Key    string `json:"key"` // as in KeyboardEvent.key
	Repeat bool   `json:"repeat"`
	Up     bool   `json:"up"` // released; only told for A and the arrows, which can be held
}

// padKeys are the keys that buttons stand for. Those after the arrows, Enter and
// Escape are not real ones: see frontend/src/input/pad.ts.
var padKeys = map[gamepad.Button]string{
	gamepad.Up: "ArrowUp", gamepad.Down: "ArrowDown", gamepad.Left: "ArrowLeft", gamepad.Right: "ArrowRight",
	gamepad.A: "Enter", gamepad.B: "Escape", gamepad.X: "Erase", gamepad.Y: "Voice",
	gamepad.LB: "PreviousTab", gamepad.RB: "NextTab", gamepad.LT: "PageUp", gamepad.RT: "PageDown",
	gamepad.ScrollUp: "ScrollUp", gamepad.ScrollDown: "ScrollDown", gamepad.ScrollLeft: "ScrollLeft", gamepad.ScrollRight: "ScrollRight",
}

// padUsed tells the page that a button did something here: its hints follow the
// device in use.
const padUsed = "Pad"

// padHold is how long View and Menu are held to be Home held.
const padHold = 500 * time.Millisecond

// padEcho is how long after a controller a key may come that it made itself:
// Steam, for one, turns buttons into keys.
const padEcho = 300 * time.Millisecond

// pad follows the buttons that work together.
type pad struct {
	view, menu bool
	both       bool // View and Menu came together, and what they mean is not known yet
	alone      bool // View is held, and nothing else was pressed since
	times      int  // they came together, to tell a late timer from the current press
}

// Meanings of a press that are not for the page.
type padAction int

const (
	padNothing padAction = iota
	padKey
	padKeyUp
	padMenu
	padBoth // View and Menu are now both held: see long
	padHome
	padList // View alone, released: the open applications
	padVolumeUp
	padVolumeDown
)

// action tells what an event means. View and Menu held together are the Home
// button, everywhere: Windows keeps the Guide button for itself. It is told once
// one is released; held longer, they are Home held instead. View held turns Up and
// Down into the volume.
func (p *pad) action(e gamepad.Event) padAction {
	down := e.Kind == gamepad.Press
	if down {
		p.alone = e.Button == gamepad.View && !p.menu
	}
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
			p.both = true
			p.times++
			return padBoth
		case p.both:
			p.both = false
			return padHome
		case down && e.Button == gamepad.Menu:
			return padMenu
		case !down && e.Button == gamepad.View && p.alone:
			p.alone = false
			return padList
		}
	default:
		if e.Kind == gamepad.Release && slices.Contains([]gamepad.Button{gamepad.A, gamepad.Up, gamepad.Down, gamepad.Left, gamepad.Right}, e.Button) {
			return padKeyUp
		}
		if e.Kind == gamepad.Release || padKeys[e.Button] == "" {
			return padNothing
		}
		if !p.view {
			return padKey
		}
		switch e.Button {
		case gamepad.Up:
			return padVolumeUp
		case gamepad.Down:
			return padVolumeDown
		}
	}
	return padNothing
}

// long tells whether View and Menu have been held since they came together for
// the given time: it is then not Home any more.
func (p *pad) long(times int) bool {
	if !p.both || p.times != times {
		return false
	}
	p.both = false
	return true
}

// padFront is what the user looks at, which may read the controllers by itself.
type padFront int

const (
	frontOther   padFront = iota // an application that is not ours: only the way home
	frontHome                    // the launcher
	frontPlayer                  // cmd/tivilauncher-twitch or cmd/tivilauncher-video
	frontBrowser                 // cmd/tivilauncher-browser
)

// takes tells whether the launcher acts on a press, rather than what is in front:
// nothing acts twice. Our own programs leave it what they have no use for.
func (f padFront) takes(action padAction, button gamepad.Button) bool {
	switch f {
	case frontHome:
		return true
	case frontPlayer, frontBrowser:
		switch action {
		case padList, padVolumeUp, padVolumeDown:
			return true
		case padKey:
			return f == frontPlayer && button == gamepad.Y
		}
	}
	return false
}

func (l *Launcher) padFront() padFront {
	if apps.InFront() {
		return frontHome
	}
	l.mu.Lock()
	main, layer := l.multi.stage.Main(), l.multi.stage.Layer()
	l.mu.Unlock()
	front := map[string]padFront{playerID: frontPlayer, videoID: frontPlayer, browserID: frontBrowser}[main]
	if layer != stage.App || front == frontOther {
		return frontOther
	}
	// Something else may be over it, that the launcher did not open.
	if window := l.apps.Window(main); window == 0 || window != uintptr(windows.GetForegroundWindow()) {
		return frontOther
	}
	return front
}

// padLeads tells whether a controller was used last, from how long ago it was and
// how long ago Windows last got a key or the mouse, which controllers are not.
func padLeads(sincePad, sinceInput time.Duration) bool {
	return sincePad <= sinceInput+padEcho
}

// padInUse tells the same for now.
func (l *Launcher) padInUse() bool {
	at := l.padAt.Load()
	return at != 0 && padLeads(time.Since(time.Unix(0, at)), update.SinceInput())
}

// watchPads lets controllers drive the home screen. An application in front reads
// them by itself, but for the way home.
func (l *Launcher) watchPads(ctx context.Context, press func(PadPress)) {
	var p pad
	var mu sync.Mutex // the timer of a long press reads p too
	_, err := gamepad.Watch(ctx, func(e gamepad.Event) {
		switch e.Kind {
		case gamepad.Connected, gamepad.Disconnected:
			if e.Kind == gamepad.Disconnected {
				mu.Lock()
				p.both, p.alone = false, false // the releases that follow are not a press
				mu.Unlock()
			}
			l.log.Info("controllers", "connected", e.Controllers)
			return
		}
		mu.Lock()
		action, times := p.action(e), p.times
		mu.Unlock()
		if e.Kind != gamepad.Release {
			// Windows does not count controllers as a sign of life.
			l.padAt.Store(time.Now().UnixNano())
			update.KeepAwake()
		}
		if l.updating() || action == padNothing {
			return
		}
		if action == padBoth {
			time.AfterFunc(padHold, func() {
				mu.Lock()
				long := p.long(times)
				mu.Unlock()
				if long && !l.updating() {
					press(PadPress{Key: padUsed})
					l.holdHome()
				}
			})
			return
		}
		if action == padHome {
			press(PadPress{Key: padUsed})
			l.goHome()
			return
		}
		if !l.padFront().takes(action, e.Button) {
			return
		}
		switch action {
		case padMenu, padList, padVolumeUp, padVolumeDown:
			press(PadPress{Key: padUsed})
		}
		switch action {
		case padMenu:
			l.togglePower()
		case padList:
			l.listApps()
		case padVolumeUp, padVolumeDown:
			if err := volume.Step(action == padVolumeUp); err != nil {
				l.log.Warn("change the volume", "error", err)
			}
		case padKey, padKeyUp:
			if e.Button == gamepad.Y && !apps.InFront() {
				l.VoiceButton()
				return
			}
			press(PadPress{Key: padKeys[e.Button], Repeat: e.Kind == gamepad.Repeat, Up: action == padKeyUp})
		}
	})
	if err != nil {
		l.log.Warn("controllers will not work", "error", err)
	}
}

// listApps shows the open applications, like Home held, when there are some.
func (l *Launcher) listApps() {
	l.mu.Lock()
	open := len(l.multi.stage.List()) > 0
	l.mu.Unlock()
	if open {
		l.holdHome()
	}
}
