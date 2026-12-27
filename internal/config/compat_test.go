package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// saved is a file as version 1.2 wrote it, with something in every section.
const saved = `{
  "version": 1,
  "ui": {"language": "en", "theme": "graphite", "layout": "shelf", "keyboard": "qwerty"},
  "twitch": {"chat": true, "language": "en"},
  "jellyfin": {"url": "https://media.example.com"},
  "weather": {"place": {"name": "Lyon", "region": "", "district": "", "country": "France", "latitude": 45.75, "longitude": 4.85, "timezone": "Europe/Paris"}},
  "assistant": {"engine": "ollama"},
  "phone": {},
  "apps": [
    {"id": "kodi", "name": "Kodi", "exe": "C:\\kodi.exe", "args": ["-fs"], "view": "", "source": "", "icon": "", "hue": 10},
    {"id": "weather", "name": "Météo", "exe": "", "args": null, "view": "weather", "source": "", "icon": "weather", "hue": 235, "hidden": true},
    {"id": "twitch", "name": "Twitch", "exe": "", "args": null, "view": "twitch", "source": "", "icon": "twitch", "hue": 325}
  ]
}`

func TestReadsWhatOlderVersionsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	if before.UI.Theme != "graphite" || before.UI.Layout != "shelf" || !before.Twitch.Chat || before.Jellyfin.URL == "" {
		t.Errorf("%+v", before)
	}
	// The applications keep their order and what was hidden; new ones come after.
	if a := before.Apps; a[0].ID != "kodi" || a[1].ID != "weather" || !a[1].Hidden || a[2].ID != "twitch" || len(a) < 4 {
		t.Errorf("%+v", a)
	}
	if err := EditLauncher(path, func(*Launcher) error { return nil }); err != nil {
		t.Fatal(err)
	}
	after, err := LoadLauncher(path)
	if err != nil || !reflect.DeepEqual(after, before) {
		t.Errorf("saved again: %+v, %v", after, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "45.75") {
		t.Errorf("the town is lost: %s, %v", data, err)
	}
	// To go back to an older version. Later changes leave it alone.
	if err := EditLauncher(path, func(l *Launcher) error { l.UI.Theme = "oled"; return nil }); err != nil {
		t.Fatal(err)
	}
	if kept, err := os.ReadFile(filepath.Join(filepath.Dir(path), BackupName)); err != nil || string(kept) != saved {
		t.Errorf("kept %s, %v", kept, err)
	}
}
