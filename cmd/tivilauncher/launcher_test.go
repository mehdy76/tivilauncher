package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/source"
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
	for name, value := range map[string]string{"theme": "graphite", "language": "en", "layout": "shelf", "chat": "true", "streams": "all", "streamCards": "one", "engine": "claude"} {
		if err := l.SetOption(name, value); err != nil {
			t.Error(err)
		}
	}
	s := l.Snapshot()
	saved, err := config.LoadLauncher(at.config)
	if want := (config.UI{Language: "en", Theme: "graphite", Layout: "shelf", Keyboard: "azerty"}); err != nil || s.UI != want || saved.UI != want ||
		s.Settings.Streams != "all" || s.Settings.Cards != "one" || !saved.Twitch.Grouped || saved.Assistant.Engine != "claude" || !s.Settings.Chat || !saved.Twitch.Chat || s.Settings.Unsaved {
		t.Errorf("now %+v %+v, saved %+v, %v", s.UI, s.Settings, saved, err)
	}
	if l.SetOption("x", "y") == nil || l.Show("x") == nil || l.SignOut("x") == nil || l.PlayItem("x") == nil || l.PlayVideo("x") == nil {
		t.Error("accepted something unknown")
	}
	if _ = l.SetOption("theme", "../x"); !l.Snapshot().Settings.Unsaved {
		t.Error("an unsaved change was not reported")
	}
}

func TestSaverSettings(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	for name, value := range map[string]string{"saver": "stars", "saverDelay": "10"} {
		if err := l.SetOption(name, value); err != nil {
			t.Error(err)
		}
	}
	saved, err := config.LoadLauncher(at.config)
	if err != nil || saved.UI.Saver != "stars" || saved.UI.SaverDelay != 10 || l.Snapshot().UI != saved.UI {
		t.Errorf("saved %+v, %v", saved.UI, err)
	}
	if l.SetOption("saverDelay", "soon") == nil {
		t.Error("accepted a delay that is not a number")
	}
}

func TestAutomaticUpdates(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	if l.Snapshot().Settings.AutoUpdate {
		t.Error("installs without asking by default")
	}
	if err := l.SetOption("autoUpdate", "true"); err != nil {
		t.Error(err)
	}
	if saved, err := config.LoadLauncher(at.config); err != nil || !saved.AutoUpdate || !l.Snapshot().Settings.AutoUpdate {
		t.Errorf("saved %v, %v", saved.AutoUpdate, err)
	}
}

func TestScaleSetting(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	for _, step := range []struct {
		value string
		want  int
	}{{"120", 120}, {"100", 0}} {
		if err := l.SetOption("scale", step.value); err != nil {
			t.Error(err)
		}
		saved, err := config.LoadLauncher(at.config)
		if err != nil || saved.UI.Scale != step.want {
			t.Errorf("%s: saved %+v, %v", step.value, saved.UI, err)
		}
	}
	if l.SetOption("scale", "large") == nil {
		t.Error("accepted a word")
	}
	// Older versions can then read the file.
	if data, err := os.ReadFile(at.config); err != nil || strings.Contains(string(data), "scale") {
		t.Errorf("written %s, %v", data, err)
	}
}

func TestHighlightSetting(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	for _, step := range [][2]string{{"strong", "strong"}, {"normal", ""}} {
		if err := l.SetOption("highlight", step[0]); err != nil {
			t.Error(err)
		}
		saved, err := config.LoadLauncher(at.config)
		if err != nil || saved.UI.Highlight != step[1] {
			t.Errorf("%s: saved %+v, %v", step[0], saved.UI, err)
		}
	}
	// Older versions can then read the file.
	if data, err := os.ReadFile(at.config); err != nil || strings.Contains(string(data), "highlight") {
		t.Errorf("written %s, %v", data, err)
	}
}

func TestDiscoverSetting(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	for _, value := range []string{"news,video-ideas", ""} {
		if err := l.SetOption("discoverOff", value); err != nil {
			t.Error(err)
		}
		if saved, err := config.LoadLauncher(at.config); err != nil || saved.UI.DiscoverOff != value {
			t.Errorf("%q: saved %+v, %v", value, saved.UI, err)
		}
	}
	if _ = l.SetOption("discoverOff", "news,,../x"); !l.Snapshot().Settings.Unsaved {
		t.Error("an invalid list was saved")
	}
}

func TestWeatherSetting(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	if err := l.SetOption("weatherOff", "air,uv"); err != nil {
		t.Error(err)
	}
	if saved, err := config.LoadLauncher(at.config); err != nil || saved.UI.WeatherOff != "air,uv" {
		t.Errorf("saved %+v, %v", saved.UI, err)
	}
	if _ = l.SetOption("weatherOff", "../x"); !l.Snapshot().Settings.Unsaved {
		t.Error("an invalid list was saved")
	}
}

func TestMotionSetting(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	for _, step := range [][2]string{{"reduced", "reduced"}, {"full", "full"}, {"system", ""}} {
		if err := l.SetOption("motion", step[0]); err != nil {
			t.Error(err)
		}
		saved, err := config.LoadLauncher(at.config)
		if err != nil || saved.UI.Motion != step[1] || l.Snapshot().UI != saved.UI {
			t.Errorf("%s: saved %+v, %v", step[0], saved.UI, err)
		}
	}
	if data, err := os.ReadFile(at.config); err != nil || strings.Contains(string(data), "motion") {
		t.Errorf("written %s, %v", data, err)
	}
}

func TestEveningSettings(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	for name, value := range map[string]string{"evening": "true", "eveningFrom": "sunset", "eveningUntil": "06:00", "eveningTheme": "oled"} {
		if err := l.SetOption(name, value); err != nil {
			t.Error(err)
		}
	}
	saved, err := config.LoadLauncher(at.config)
	if err != nil || !saved.UI.Evening || saved.UI.EveningFrom != "sunset" || saved.UI.EveningUntil != "06:00" || saved.UI.EveningTheme != "oled" {
		t.Errorf("saved %+v, %v", saved.UI, err)
	}
	if _ = l.SetOption("eveningUntil", "25:00"); !l.Snapshot().Settings.Unsaved {
		t.Error("an hour that does not exist was saved")
	}
}

func TestModelSettings(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	told := make(chan Snapshot, 20)
	l.emit = func(s Snapshot) { told <- s }
	l.listModels = func(context.Context, string) ([]string, error) { return []string{"a:1", "b:1"}, nil }
	if err := l.Show("settings"); err != nil {
		t.Fatal(err)
	}
	for s := range told {
		if slices.Equal(s.Settings.Models, []string{"a:1", "b:1"}) {
			break
		}
	}
	for _, step := range [][2]string{{"model", "b:1"}, {"engine", "claude"}, {"model", "claude-sonnet-5-6"}, {"engine", "groq"}, {"model", "openai/gpt-oss-20b"}} {
		if err := l.SetOption(step[0], step[1]); err != nil {
			t.Error(err)
		}
	}
	s := l.Snapshot()
	saved, err := config.LoadLauncher(at.config)
	if want := (config.Assistant{Engine: "groq", Model: "b:1", ClaudeModel: "claude-sonnet-5-6", GroqModel: "openai/gpt-oss-20b"}); err != nil || saved.Assistant != want {
		t.Errorf("saved %+v, %v", saved.Assistant, err)
	}
	if s.Assistant.Model != "openai/gpt-oss-20b" || !slices.Contains(s.Settings.Models, s.Assistant.Model) {
		t.Errorf("model %q of %q", s.Assistant.Model, s.Settings.Models)
	}
}

func TestSearchWithoutAccount(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	if _, err := l.SearchJellyfin(t.Context(), "dune"); !errors.Is(err, source.ErrSignedOut) {
		t.Errorf("Jellyfin: %v", err)
	}
	for _, everywhere := range []bool{false, true} {
		if _, err := l.SearchYouTube(t.Context(), "dune", everywhere); !errors.Is(err, source.ErrSignedOut) {
			t.Errorf("YouTube, everywhere = %v: %v", everywhere, err)
		}
	}
}

func TestAppOrder(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	all := func(list []config.App) (ids []string) {
		for _, app := range list {
			ids = append(ids, app.ID)
		}
		return ids
	}
	before := all(l.appList())
	if err := l.SetAppHidden(before[1], true); err != nil {
		t.Fatal(err)
	}
	// The first one goes last, around the hidden one.
	ids := append(slices.Clone(before[2:]), before[0])
	if err := l.SetAppOrder(ids); err != nil {
		t.Fatal(err)
	}
	want := append([]string{before[2], before[1]}, ids[1:]...)
	saved, err := config.LoadLauncher(at.config)
	if got := all(l.appList()); err != nil || !slices.Equal(got, want) || !slices.Equal(all(saved.Apps), want) {
		t.Errorf("now %v, saved %v, want %v, %v", got, all(saved.Apps), want, err)
	}
	twice := slices.Clone(ids)
	twice[0] = twice[1]
	for _, wrong := range [][]string{nil, before, ids[1:], twice} {
		if l.SetAppOrder(wrong) == nil {
			t.Errorf("accepted %v", wrong)
		}
	}
	if got := all(l.appList()); !slices.Equal(got, want) {
		t.Errorf("a refused order changed the list: %v", got)
	}
}

func TestSteamShowsOnceInstalled(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	look := func() (ids []string, setting AppSetting) {
		s := l.Snapshot()
		for _, app := range s.Apps {
			ids = append(ids, app.ID)
		}
		i := slices.IndexFunc(s.Settings.Apps, func(a AppSetting) bool { return a.ID == "steam" })
		return ids, s.Settings.Apps[i]
	}
	l.installed["steam"] = false
	ids, setting := look()
	if slices.Contains(ids, "steam") || setting.Installed || setting.Hidden {
		t.Errorf("not installed: %v, %+v", ids, setting)
	}
	// The page only knows those that show.
	slices.Reverse(ids)
	if err := l.SetAppOrder(ids); err != nil {
		t.Error(err)
	}
	if got, _ := look(); !slices.Equal(got, ids) {
		t.Errorf("sorted %v, want %v", got, ids)
	}
	l.installed["steam"] = true
	if ids, setting = look(); !slices.Contains(ids, "steam") || !setting.Installed {
		t.Errorf("installed: %v, %+v", ids, setting)
	}
	if err := l.SetAppHidden("steam", true); err != nil {
		t.Error(err)
	}
	if ids, setting = look(); slices.Contains(ids, "steam") || !setting.Hidden {
		t.Errorf("hidden: %v, %+v", ids, setting)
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
