package main

import (
	"log/slog"
	"testing"
	"time"

	"tivilauncher/internal/config"
	"tivilauncher/internal/stage"
)

func TestOnScreen(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	expect := func(what, want string, unused time.Duration) {
		t.Helper()
		if id, name := l.onScreen(unused); id != want || (id == "") != (name == "") {
			t.Errorf("%s: %q (%q), want %q", what, id, name, want)
		}
	}
	expect("the home screen", launcherID, 0)
	expect("the home screen, left alone", "", time.Hour)
	l.screen = screenTwitch
	expect("the list of Twitch", "twitch", 0)
	l.screen = screenSettings
	expect("the settings", launcherID, 0)

	l.multi.stage.Full("youtube")
	expect("a video", "youtube", 3*time.Hour)
	l.multi.stage.Over(stage.Menu)
	expect("a menu over it", "youtube", 0)
	l.multi.stage.Full(playerID)
	expect("the player of Twitch", "twitch", 0)
	l.menu.Black = true
	expect("a black screen", "", 0)
	l.menu.Black = false
	l.multi.stage.Leave()
	expect("the home screen, over what is paused", launcherID, 0)
	l.multi.stage.ToCorner("youtube")
	expect("a small picture over the home screen", "youtube", 3*time.Hour)
}
