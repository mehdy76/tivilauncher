package main

import (
	"context"
	"strings"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/phone"
	"tivilauncher/internal/remote"
	"tivilauncher/internal/shortcuts"
)

func (l *Launcher) watchShortcuts(ctx context.Context) error {
	return shortcuts.Watch(ctx, l.front, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return !l.cfg.ShortcutsOff
	}, l.shortcut)
}

// front tells what has the keyboard.
func (l *Launcher) front() shortcuts.Front {
	switch l.phoneLine().Mode {
	case phone.ModeLine:
		return shortcuts.Typing
	case phone.ModeOrder:
		return shortcuts.Ours
	}
	l.mu.Lock()
	list := l.multi.stage.List()
	l.mu.Unlock()
	if len(list) == 0 {
		return shortcuts.Elsewhere
	}
	window, exe := apps.Foreground()
	for _, open := range list {
		l.mu.Lock()
		steam := l.tile(open.ID).Steam()
		l.mu.Unlock()
		switch {
		case steam:
			if window != 0 && l.apps.Front(open.ID) == window {
				return shortcuts.Game
			}
		case exe == "" || !strings.EqualFold(exe, l.apps.Exe(open.ID)):
		case open.ID == browserID:
			return shortcuts.Browser
		case open.ID == playerID || open.ID == videoID || isCast(open.ID):
			return shortcuts.Ours
		default:
			return shortcuts.App
		}
	}
	return shortcuts.Elsewhere
}

// shortcut does what a button of the remote does.
func (l *Launcher) shortcut(action shortcuts.Action) {
	if l.updating() {
		return
	}
	switch action {
	case shortcuts.Home:
		l.goHome()
	case shortcuts.List:
		l.holdHome()
	case shortcuts.Power:
		l.togglePower()
	case shortcuts.Voice:
		l.VoiceButton()
	case shortcuts.Back:
		if err := pressKey(remote.KeyEscape, pressTime); err != nil {
			l.log.Warn("cannot go back", "error", err)
		}
	}
}
