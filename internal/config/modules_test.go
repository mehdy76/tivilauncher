package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tivilauncher/internal/modules"
	"tivilauncher/internal/qbittorrent"
)

// The settings of the modules are in the file next to the others, as before they
// were modules.
func TestModuleSettings(t *testing.T) {
	const section = `{"place":{"name":"Lyon","region":"","district":"","country":"France","latitude":45.75,"longitude":4.85,"timezone":"Europe/Paris"}}`
	path := filepath.Join(t.TempDir(), "launcher.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"weather":`+section+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EditLauncher(path, func(l *Launcher) error { l.UI.Theme = "oled"; return nil }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(saved["weather"]); !strings.Contains(string(got), `"name":"Lyon"`) || saved["modules"] != nil {
		t.Errorf("saved %s", data)
	}
	for _, id := range modules.IDs() {
		if _, err := ParseLauncher([]byte(`{"version":1,"` + id + `":{"unknown":1}}`)); err == nil || !strings.Contains(err.Error(), id) {
			t.Errorf("%s: unknown field: %v", id, err)
		}
	}
}

// An older version refuses a section that it does not know.
func TestEmptyModulesAreLeftOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	sections := func(change func(*Launcher) error) string {
		t.Helper()
		if err := EditLauncher(path, change); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	data := sections(func(l *Launcher) error { l.UI.Theme = "oled"; return nil })
	for _, id := range modules.IDs() {
		if strings.Contains(data, `"`+id+`"`) {
			t.Errorf("%s is in %s", id, data)
		}
	}
	address := func(url string) func(*Launcher) error {
		return func(l *Launcher) error {
			l.SetModule(qbittorrent.ID, &qbittorrent.Settings{URL: url})
			return nil
		}
	}
	if data := sections(address("http://nas:8080")); !strings.Contains(data, `"url": "http://nas:8080"`) {
		t.Errorf("saved %s", data)
	}
	if data := sections(address("")); strings.Contains(data, `"qbittorrent"`) {
		t.Errorf("still in %s", data)
	}
	if err := EditLauncher(path, address("http://admin:pw@nas")); err == nil {
		t.Error("a password in the address was accepted")
	}
}

func TestSetModuleLeavesTheCopies(t *testing.T) {
	l := DefaultLauncher()
	before := l
	id := modules.IDs()[0]
	l.SetModule(id, modules.All[0].Settings())
	if before.Modules[id] == l.Modules[id] {
		t.Error("a copy was changed too")
	}
}
