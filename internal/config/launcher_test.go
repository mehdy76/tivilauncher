package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLauncherDefaults(t *testing.T) {
	got, err := ParseLauncher([]byte(`{"version":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, DefaultLauncher()) {
		t.Errorf("got %+v", got)
	}
}

func TestLauncherOverrides(t *testing.T) {
	got, err := ParseLauncher([]byte(`{"version":1,"ui":{"language":"en"},
		"apps":[{"id":"kodi","name":"Kodi","exe":"C:\\kodi.exe"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.UI.Language != "en" || got.UI.Layout != DefaultLauncher().UI.Layout {
		t.Errorf("ui = %+v", got.UI)
	}
	if len(got.Apps) != 1 || got.Apps[0].ID != "kodi" || got.Apps[0].Icon != "" || got.Apps[0].Args != nil {
		t.Errorf("apps = %+v, want no leftover from the defaults", got.Apps)
	}
}

func TestLauncherRejected(t *testing.T) {
	for name, c := range map[string]struct{ json, want string }{
		"version":   {`{}`, "version is 0"},
		"typo":      {`{"version":1,"ui":{"langage":"fr"}}`, "unknown field"},
		"no apps":   {`{"version":1,"apps":[]}`, "at least one"},
		"duplicate": {`{"version":1,"apps":[{"id":"a","name":"A","exe":"a"},{"id":"a","name":"A","exe":"a"}]}`, "duplicate"},
		"no exe":    {`{"version":1,"apps":[{"id":"a","name":"A"}]}`, "one of exe, view and url"},
		"both":      {`{"version":1,"apps":[{"id":"a","name":"A","exe":"a","view":"twitch"}]}`, "one of exe, view and url"},
		"bad view":  {`{"version":1,"apps":[{"id":"a","name":"A","view":"x"}]}`, "unknown view"},
		"client id": {`{"version":1,"twitch":{"clientId":"<your id>"}}`, "twitch.clientId"},
		"bad theme": {`{"version":1,"ui":{"theme":"../x"}}`, "ui.theme"},
		"unseen":    {`{"version":1,"ui":{"transparency":95}}`, "ui.transparency"},
	} {
		if _, err := ParseLauncher([]byte(c.json)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
}

func TestSteamJoinsSavedLists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	for list, want := range map[string]string{
		`{"id":"a","name":"A","exe":"a"}`:                           "steam",
		`{"id":"games","name":"Jeux","exe":"D:\\Steam\\Steam.exe"}`: "games",
		`{"id":"steam","name":"Steam","exe":"C:\\other.exe"}`:       "steam",
		`{"id":"notsteam","name":"Other","exe":"C:\\notsteam.exe"}`: "steam",
	} {
		if err := os.WriteFile(path, []byte(`{"version":1,"apps":[`+list+`]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := LoadLauncher(path)
		if err != nil {
			t.Fatal(err)
		}
		var found []string
		for _, app := range l.Apps {
			if app.Steam() || app.ID == "steam" {
				found = append(found, app.ID)
			}
		}
		if len(found) != 1 || found[0] != want {
			t.Errorf("%s: %v, want %s", list, found, want)
		}
	}
}

func TestOldListsGetTheSourceOfYouTube(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	for exe, want := range map[string]string{
		`%LOCALAPPDATA%\\Programs\\VacuumTube\\VacuumTube.exe`: SourceYouTube,
		`C:\\browser.exe`: "", // cannot be told what to play
	} {
		data := `{"version":1,"apps":[{"id":"youtube","name":"YouTube","exe":"` + exe + `"}]}`
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if l, err := LoadLauncher(path); err != nil || l.Apps[0].Source != want {
			t.Errorf("%s: %+v, %v", exe, l.Apps, err)
		}
	}
}
