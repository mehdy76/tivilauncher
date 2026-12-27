package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/module"
	"tivilauncher/internal/secret"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/voice"
)

type fakeModule struct{ asked string }

func (*fakeModule) Run(context.Context)     {}
func (*fakeModule) State() any              { return "state" }
func (*fakeModule) Tool(string) module.Tool { return module.Tool{} }
func (f *fakeModule) Call(_ context.Context, method string, argument json.RawMessage) (any, error) {
	f.asked = method + string(argument)
	return "answer", nil
}

func TestModules(t *testing.T) {
	fake := &fakeModule{}
	l := &Launcher{modules: []running{{module.Module{ID: "tides", Screens: []string{"harbour"}}, fake}}}
	if answer, err := l.CallModule(t.Context(), "tides", "find", json.RawMessage(`"x"`)); err != nil || answer != "answer" || fake.asked != `find"x"` {
		t.Errorf("answered %v, %v to %q", answer, err, fake.asked)
	}
	if _, err := l.CallModule(t.Context(), "moon", "find", nil); err == nil {
		t.Error("an unknown module answered")
	}
	if !l.ofModule("tides") || !l.ofModule("harbour") || l.ofModule("settings") {
		t.Error("wrong screens")
	}
	if states := l.moduleStates(); len(states) != 1 || states["tides"] != "state" {
		t.Errorf("states %v", states)
	}
}

func TestModuleHost(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	host := l.host(module.Module{ID: "tides", Screens: []string{"harbour"}}, at.data)
	for screen, want := range map[string]bool{"tides": true, "harbour": true, "weather": false, screenHome: false} {
		if l.setScreen(screen); host.Shown() != want {
			t.Errorf("%s: shown %v", screen, !want)
		}
		if home := screen == screenHome; host.AtHome() != home {
			t.Errorf("%s: at home %v", screen, !home)
		}
	}
	l.setScreen("tides")
	l.arrange(func(s *stage.Stage) { s.Full("film"); s.Over(stage.Menu) })
	if l.layer() == stage.Page || host.Shown() {
		t.Errorf("shown under %q", l.layer())
	}
	if host.AtHome() {
		t.Error("at home under the menu")
	}
	if l.arrange(func(s *stage.Stage) { s.Over(stage.Home) }); !host.AtHome() {
		t.Error("not at home over a film")
	}
	if err := host.Secret.Save([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if data, err := secret.File(filepath.Join(at.data, "tides.secret")).Load(); err != nil || string(data) != "x" {
		t.Errorf("kept %q, %v", data, err)
	}
}

// The tile of the videos is not the one that plays, whose name is nearly the same.
func TestVideosAreNotTheVideo(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	if got := l.understand("ouvre les vidéos"); got != (voice.Intent{Kind: voice.Open, App: "videos"}) {
		t.Errorf("opens %+v", got)
	}
	l.arrange(func(s *stage.Stage) { s.Full(videoID) })
	for text, want := range map[string]voice.Intent{
		"ferme la vidéo":              {Kind: voice.Close, App: videoID},
		"mets la vidéo dans un coin":  {Kind: voice.Corner, App: videoID},
		"mets la vidéo en pause":      {Kind: voice.Pause},
		"montre les vidéos":           {Kind: "videos"},
		"cherche des vidéos de chats": {Kind: voice.Ask, Text: "cherche des vidéos de chats"},
	} {
		if got := l.understand(text); got != want {
			t.Errorf("%q: %+v", text, got)
		}
	}
}
