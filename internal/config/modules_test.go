package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tivilauncher/internal/modules"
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

func TestSetModuleLeavesTheCopies(t *testing.T) {
	l := DefaultLauncher()
	before := l
	id := modules.IDs()[0]
	l.SetModule(id, modules.All[0].Settings())
	if before.Modules[id] == l.Modules[id] {
		t.Error("a copy was changed too")
	}
}
