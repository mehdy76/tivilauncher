package main

import (
	"log/slog"
	"path/filepath"
	"testing"

	"tivilauncher/internal/config"
)

func TestHealth(t *testing.T) {
	var h health
	for i, step := range []struct{ works, starting, good bool }{
		{false, true, true},   // still starting
		{false, false, false}, // never came
		{true, false, true},
		{false, true, false}, // it worked before: no grace
	} {
		if h.update(step.works, step.starting); h.good != step.good {
			t.Errorf("step %d: good = %v", i, h.good)
		}
	}
}

func testPaths(t *testing.T) paths {
	dir := t.TempDir()
	return paths{config: filepath.Join(dir, "launcher.json"), programs: dir, data: dir}
}

func TestSettings(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	l.togglePower()
	if err := l.Show("settings"); err != nil || l.Snapshot().Menu.Open || l.Snapshot().Screen != "settings" {
		t.Fatalf("snapshot = %+v, %v", l.Snapshot(), err)
	}
	for name, value := range map[string]string{"theme": "graphite", "language": "en", "layout": "shelf", "chat": "true", "streams": "all", "engine": "claude"} {
		if err := l.SetOption(name, value); err != nil {
			t.Error(err)
		}
	}
	s := l.Snapshot()
	saved, err := config.LoadLauncher(at.config)
	if want := (config.UI{Language: "en", Theme: "graphite", Layout: "shelf", Keyboard: "azerty"}); err != nil || s.UI != want || saved.UI != want ||
		s.Settings.Streams != "all" || saved.Assistant.Engine != "claude" || !s.Settings.Chat || !saved.Twitch.Chat || s.Settings.Unsaved {
		t.Errorf("now %+v %+v, saved %+v, %v", s.UI, s.Settings, saved, err)
	}
	if l.SetOption("x", "y") == nil || l.Show("x") == nil || l.SignOut("x") == nil || l.PlayItem("x") == nil {
		t.Error("accepted something unknown")
	}
	if _ = l.SetOption("theme", "../x"); !l.Snapshot().Settings.Unsaved {
		t.Error("an unsaved change was not reported")
	}
}

func TestPowerMenu(t *testing.T) {
	shown, quit := 0, false
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit, l.showHome, l.quit = func(Snapshot) {}, func() { shown++ }, func(int) { quit = true }

	l.togglePower()
	if !l.Snapshot().Menu.Open || shown != 1 {
		t.Fatal("the menu did not open on the home screen")
	}
	l.togglePower()
	if l.Snapshot().Menu.Open {
		t.Error("a second press did not close the menu")
	}
	l.togglePower()
	l.goHome()
	if l.Snapshot().Menu.Open {
		t.Error("Home did not close the menu")
	}
	if err := l.Open("twitch"); err != nil || l.Snapshot().Screen != "twitch" {
		t.Errorf("Twitch screen: %q, %v", l.Snapshot().Screen, err)
	}
	l.togglePower()
	l.togglePower()
	if l.Snapshot().Screen != "twitch" {
		t.Error("the menu lost the screen under it")
	}
	l.goHome()
	if l.Snapshot().Screen != "" {
		t.Error("Home did not leave the Twitch screen")
	}
	if l.Play("channel", "--evil") == nil || l.Play("x", "someone") == nil || l.Open(playerID) == nil {
		t.Error("played a channel that is not in the list")
	}
	if l.Power("explode") == nil {
		t.Error("an unknown action was accepted")
	}
	if err := l.Power("desktop"); err != nil || !quit {
		t.Errorf("desktop: quit = %v, %v", quit, err)
	}
}
