package main

import (
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/files"
	"tivilauncher/internal/jellyfin"
	"tivilauncher/internal/stage"
)

func TestTVForPhones(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	view, ok := l.phoneShow("").(PhoneView)
	if !ok || len(view.Apps) == 0 || view.Open == nil || view.Beside {
		t.Fatalf("view = %+v", view)
	}
	for id := range view.Modules {
		for _, m := range l.modules {
			if m.ID == id && len(m.Phone) == 0 {
				t.Errorf("%s is told to phones", id)
			}
		}
	}
	if view.Modules["qbittorrent"] == nil || view.Modules["seerr"] == nil {
		t.Errorf("modules = %v", view.Modules)
	}
	if told := view.Modules["files"]; told != (files.State{}) {
		t.Errorf("of the files, phones are told %+v", told)
	}
	// It is refreshed as often as on its own screen.
	host := l.host(l.modules[1].Module, t.TempDir())
	if host.Shown() {
		t.Error("shown before anybody looks")
	}
	l.phoneShow(l.modules[1].ID)
	if !host.Shown() {
		t.Error("a phone looks at it, and it does not know")
	}
}

func TestThemeForPhones(t *testing.T) {
	cfg := config.DefaultLauncher()
	cfg.UI.Theme = "nordic"
	l := newLauncher(cfg, false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	// The evening theme is only known to the page, which tells it.
	for _, want := range []string{"nordic", "oled"} {
		if got := l.phoneShow("").(PhoneView).Theme; got != want {
			t.Errorf("theme = %q, want %q", got, want)
		}
		l.ShownTheme("oled")
	}
}

// Looks at this PC, as a phone does.
func TestStatsForPhones(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	defer l.phoneLooks.Close()
	got, err := l.phoneDo(t.Context(), "stats", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	said, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(said), `"disks":[{`) || strings.Contains(string(said), "programs") || strings.Contains(string(said), "processes") {
		t.Errorf("told = %s", said)
	}
}

func TestPicturesForPhones(t *testing.T) {
	items := []jellyfin.Item{{ID: "a", Image: "http://nas/a"}, {ID: "b"}}
	got := forPhone(items)
	if got[0].Image != "picture/a" || got[1].Image != "" || items[0].Image != "http://nas/a" {
		t.Errorf("got %+v from %+v", got, items)
	}
}

func TestActionsOfPhones(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	do := func(name, argument string) error {
		_, err := l.phoneDo(t.Context(), name, json.RawMessage(argument))
		return err
	}
	for _, test := range []struct{ name, argument string }{
		{"x", `{}`},
		{"play", `[]`},
		{"play", `{"source":"x","id":"1"}`},
		{"play", `{"source":"twitch","kind":"channel","id":"--config=x"}`},
		{"play", `{"source":"twitch","kind":"x","id":"1"}`},
		{"twitch", `{"method":"say","id":"1","text":" "}`},
		{"twitch", `{"method":"streams"}`}, // signed out
		{"play", `{"source":"jellyfin","id":"unknown"}`},
		{"play", `{"source":"youtube","id":"unknown"}`},
		{"open", `{"id":"unknown"}`},
		{"fill", `{"id":"twitch-player"}`},
		{"corner", `{"id":"twitch-player"}`},
		{"close", `{"id":"twitch-player"}`},
		{"stream", `{"id":"zed","method":"full"}`},
		{"stream", `{"id":"zed","method":"close"}`},
		// They would change the server, or tell where the user lives.
		{"module", `{"id":"seerr","method":"connect","argument":{}}`},
		{"module", `{"id":"seerr","method":"forget","argument":{}}`},
		{"module", `{"id":"qbittorrent","method":"forget"}`},
		{"module", `{"id":"weather","method":"search"}`},
		// Nor what the disks hold, before the user allows it.
		{"module", `{"id":"files","method":"phone-list","argument":{"path":"C:\\"}}`},
		{"module", `{"id":"files","method":"phones","argument":{"on":true}}`},
		{"module", `{"id":"files","method":"start"}`},
		{"watch", `{"id":"files","path":"C:\\film.mkv"}`},
		{"watch", `{"id":"weather","path":"C:\\film.mkv"}`},
		{"video", `{"do":"","path":"C:\\film.mkv"}`},
		{"module", `{"id":"files","method":"list","argument":{"path":"C:\\"}}`},
	} {
		if do(test.name, test.argument) == nil {
			t.Errorf("accepted %s %s", test.name, test.argument)
		}
	}
	if err := do("module", `{"id":"qbittorrent","method":"pause","argument":"x"}`); err == nil || strings.Contains(err.Error(), errNotForPhones.Error()) {
		t.Errorf("pause does not reach the module: %v", err)
	}
	l.arrange(func(s *stage.Stage) { s.Full(playerID) })
	if err := do("corner", `{"id":"twitch-player"}`); err != nil || l.phoneShow("").(PhoneView).Open[0].Mode != stage.Corner {
		t.Errorf("corner: %v", err)
	}
	if err := do("fill", `{"id":"twitch-player"}`); err != nil || l.phoneShow("").(PhoneView).Open[0].Mode != stage.Main {
		t.Errorf("fill: %v", err)
	}
}
