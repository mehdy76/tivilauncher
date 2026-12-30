package main

import (
	"context"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/media"
	"tivilauncher/internal/sound"
	"tivilauncher/internal/video"
)

// releaseWait is how long a button may keep an application from getting the remote.
const releaseWait = time.Second

// windowHands are the hands of the real screen.
type windowHands struct {
	l        *Launcher
	home     *application.WebviewWindow
	windowed bool // a normal window, that nothing is laid under
}

func newWindowHands(l *Launcher, home *application.WebviewWindow, windowed bool) *windowHands {
	return &windowHands{l: l, home: home, windowed: windowed}
}

func (h *windowHands) handle() uintptr { return uintptr(h.home.NativeWindow()) }

func (h *windowHands) warn(what string, err error) {
	if err != nil {
		h.l.log.Warn("windows", "doing", what, "error", err)
	}
}

// prepare makes the window of the page one that can be laid over a video.
func (h *windowHands) prepare() {
	if !h.windowed {
		h.warn("prepare the page", apps.Overlay(h.handle()))
	}
}

func (h *windowHands) place(id string, place apps.Place) {
	h.warn("place "+id, h.l.apps.Place(id, place))
}

func (h *windowHands) strays(id string, place apps.Place) bool { return h.l.apps.Strays(id, place) }

func (h *windowHands) fade(id string, corner bool, transparency int) {
	w := h.l.apps.Window(id)
	switch {
	case w == 0:
	case id == playerID || id == videoID:
		// Its pictures are windows of their own, for Twitch some small ones over another.
		apps.SetTransparency(w, transparency)
	case corner:
		h.warn("fade "+id, apps.Fade(w, transparency))
	default:
		h.warn("fade "+id, apps.Fade(w, 0))
	}
}

func (h *windowHands) focus(id string) {
	keyboard.WaitReleased(releaseWait) // YouTube obeys a key that is released
	if w := h.l.apps.Front(id); w != 0 {
		h.warn("focus "+id, apps.Focus(w))
	}
}

func (h *windowHands) mute(id string, muted bool) {
	_, err := sound.Mute(h.l.apps.Exe(id), muted)
	h.warn("sound of "+id, err)
}

func (h *windowHands) sounds(id string) bool {
	heard, err := sound.Heard(h.l.apps.Exe(id))
	h.warn("listen to "+id, err)
	return heard
}

func (h *windowHands) pause(id string) int { return h.l.pauseApp(id) }

func (h *windowHands) resume(id string) {
	switch {
	case id == videoID:
		h.warn("resume "+id, h.l.Video(string(video.Play), 0))
		return
	case showsPages(id):
		if w := h.l.apps.Window(id); w != 0 {
			apps.SetResting(w, false)
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), pauseTimeout)
	defer cancel()
	_, err := media.Resume(ctx, h.l.apps.Exe(id))
	h.warn("resume "+id, err)
}

func (h *windowHands) raise() {
	h.home.Show()
	if !h.windowed {
		h.warn("raise the page", apps.Raise(h.handle()))
	}
	h.home.Focus() // gives the keyboard to the page
	h.warn("focus the page", apps.Focus(h.handle()))
}

func (h *windowHands) lower() {
	if !h.windowed {
		h.warn("lower the page", apps.Lower(h.handle()))
	}
}

func (h *windowHands) onTop(id string) {
	if w := h.l.apps.Window(id); w != 0 {
		h.warn("raise "+id, apps.OnTop(w))
	}
}

func (h *windowHands) keepOnTop(id string) {
	if w := h.l.apps.Window(id); w != 0 {
		h.warn("keep "+id+" above", apps.KeepOnTop(w))
	}
}

func (h *windowHands) under(id string) {
	if w := h.l.apps.Window(id); w != 0 {
		h.warn("lay the page over "+id, apps.Under(w, h.handle()))
	}
}

// showsPages is for our programs that play in pages. Windows cannot tell one from the
// other: they are told to rest instead, and what the user paused in them stays so.
func showsPages(id string) bool { return id == playerID || id == browserID }

// pauseApp returns how many of its videos were playing.
func (l *Launcher) pauseApp(id string) int {
	if id == videoID {
		return l.pauseVideo()
	}
	if showsPages(id) {
		w := l.apps.Window(id)
		if w == 0 {
			return 0
		}
		apps.SetResting(w, true)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), pauseTimeout)
	defer cancel()
	paused, err := media.Pause(ctx, l.apps.Exe(id))
	if err != nil {
		l.log.Warn("cannot pause", "app", id, "error", err)
	}
	return paused
}

// previewing draws the live pictures of the list of the applications.
func (h *windowHands) previewing() func([]PreviewArea) {
	previews := apps.NewPreviews(h.handle)
	return func(areas []PreviewArea) {
		var list []apps.Preview
		for _, a := range areas {
			id, login, _ := strings.Cut(a.ID, ":")
			w := h.l.apps.Front(id)
			if w != 0 && apps.Minimised(w) {
				w = h.l.apps.Window(id) // Big Picture, rather than a game without a picture
			}
			if w != 0 {
				list = append(list, apps.Preview{Source: apps.Picture(w, h.l.streamIndex(login)), X: a.X, Y: a.Y, Width: a.Width, Height: a.Height})
			}
		}
		if len(list) == 0 {
			previews.Clear()
			return
		}
		previews.Show(list)
	}
}
