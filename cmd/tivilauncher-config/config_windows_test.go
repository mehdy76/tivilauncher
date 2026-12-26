package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tivilauncher/internal/config"
)

func TestSaveKeepsWhatThePageDoesNotShow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	before := `{"version":1,"jellyfin":{"url":"https://tv.example","device":"salon"},"startup":[{"exe":"a.exe","args":["--x","two words","q\"uote"]}]}`
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	want, err := config.LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	if refused := save(path, Settings{}, fromLauncher(want)); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	if got, err := config.LoadLauncher(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v, %v\nwant %+v", got, err, want)
	}
}

func TestSaveRefuses(t *testing.T) {
	for want, change := range map[string]func(*Settings){
		"":            func(s *Settings) { s.Server = "tv.example/web/index.html"; s.Apps[0].Hidden = true },
		fieldServer:   func(s *Settings) { s.Server = "http://tv.example" },
		fieldClientID: func(s *Settings) { s.ClientID = "a b" },
		fieldApps:     func(s *Settings) { s.Apps[1].Name = " " },
		fieldStartup:  func(s *Settings) { s.Startup = []Program{{}} },
		fieldFile:     func(s *Settings) { s.UI.Theme = "../x" },
	} {
		path := filepath.Join(t.TempDir(), "launcher.json")
		s := fromLauncher(config.DefaultLauncher())
		change(&s)
		if got := save(path, fromLauncher(config.DefaultLauncher()), s); got != want {
			t.Errorf("refused %q, want %q", got, want)
		}
		if _, err := os.Stat(path); (err == nil) != (want == "") {
			t.Errorf("%q: file written: %v", want, err == nil)
		}
	}
	s := fromLauncher(config.DefaultLauncher())
	for i := range s.Apps {
		s.Apps[i].Hidden = true
	}
	if got := save(filepath.Join(t.TempDir(), "l.json"), Settings{}, s); got != fieldApps {
		t.Errorf("an empty home screen gave %q", got)
	}
}

func TestSaveKeepsWhatTheTVChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	last := fromLauncher(config.DefaultLauncher())
	if err := config.EditLauncher(path, func(l *config.Launcher) error {
		l.Jellyfin.URL, l.UI.Theme, l.Apps[0].Hidden = "https://tv.example", "graphite", true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s := fromLauncher(config.DefaultLauncher())
	s.Chat, s.Apps[1].Name = true, "Films"
	if refused := save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if err != nil || got.Jellyfin.URL == "" || got.UI.Theme != "graphite" || !got.Apps[0].Hidden {
		t.Errorf("undid the TV: %+v, %v", got, err)
	}
	if !got.Twitch.Chat || got.Apps[1].Name != "Films" {
		t.Errorf("lost the change: %+v", got)
	}
}
