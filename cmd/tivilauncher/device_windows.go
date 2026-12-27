package main

import (
	"context"

	"tivilauncher/internal/rawinput"
)

// What the user may hold, as frontend/src/input/device.svelte.ts names it. The page
// finds the mouse by itself.
const (
	deviceRemote   = "remote"
	deviceKeyboard = "keyboard"
	devicePad      = "pad"
)

// device is what was used last.
func (l *Launcher) device() string {
	if l.padInUse() {
		return devicePad
	}
	return l.keys()
}

// keys is what the last key came from.
func (l *Launcher) keys() string {
	if l.typed.Load() {
		return deviceKeyboard
	}
	return deviceRemote
}

// watchKeys tells when the keys come from a keyboard, and when they come from the
// remote again: they are the same ones, and the page cannot know.
func (l *Launcher) watchKeys(ctx context.Context, changed func(device string)) {
	listener, err := rawinput.WatchOrigins(func(origin rawinput.Origin) {
		if typed := origin == rawinput.Typed; l.typed.Swap(typed) != typed {
			changed(l.keys())
		}
	})
	if err != nil {
		l.log.Warn("the hints will not follow the keyboard", "error", err)
		return
	}
	context.AfterFunc(ctx, func() { _ = listener.Stop() })
}
