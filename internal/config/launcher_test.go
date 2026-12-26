package config

import (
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
		"no exe":    {`{"version":1,"apps":[{"id":"a","name":"A"}]}`, "either exe or view"},
		"both":      {`{"version":1,"apps":[{"id":"a","name":"A","exe":"a","view":"twitch"}]}`, "either exe or view"},
		"bad view":  {`{"version":1,"apps":[{"id":"a","name":"A","view":"x"}]}`, "unknown view"},
		"client id": {`{"version":1,"twitch":{"clientId":"<your id>"}}`, "twitch.clientId"},
		"bad theme": {`{"version":1,"ui":{"theme":"../x"}}`, "ui.theme"},
	} {
		if _, err := ParseLauncher([]byte(c.json)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want it to mention %q", name, err, c.want)
		}
	}
}
