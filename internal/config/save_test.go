package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditLauncher(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "launcher.json")
	edit := func(change func(*Launcher)) error {
		return EditLauncher(path, func(l *Launcher) error { change(l); return nil })
	}
	if err := errors.Join(edit(func(l *Launcher) { l.UI.Theme = "graphite" }), edit(func(l *Launcher) { l.Twitch.Chat = true })); err != nil {
		t.Fatal(err)
	}
	got, err := LoadLauncher(path)
	if err != nil || got.UI.Theme != "graphite" || got.UI.Layout != "columns" || !got.Twitch.Chat {
		t.Errorf("got %+v, %v", got, err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "apps") {
		t.Error("the default applications were frozen in the file")
	}

	custom := `{"version":1,"twitch":{"clientId":"abc"},"startup":[{"exe":"b.exe"}],"apps":[{"id":"a","name":"A","exe":"%X%\\a.exe","hue":3}]}`
	if err := os.WriteFile(path, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := edit(func(l *Launcher) { l.Twitch.Chat = true }); err != nil {
		t.Fatal(err)
	}
	if got, err = LoadLauncher(path); err != nil || got.Twitch.ClientID != "abc" || got.Apps[0].Exe != `%X%\a.exe` || len(got.Startup) != 1 {
		t.Errorf("lost something: %+v, %v", got, err)
	}

	before, _ := os.ReadFile(path)
	if edit(func(l *Launcher) { l.UI.Theme = "../x" }) == nil || edit(func(l *Launcher) { l.Apps[0].Hidden = true }) == nil {
		t.Error("accepted an invalid change")
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("an invalid change was written")
	}
	broken := `{"version":1,"ui":`
	_ = os.WriteFile(path, []byte(broken), 0o600)
	if edit(func(*Launcher) {}) == nil {
		t.Error("overwrote a broken file")
	}
	if after, _ := os.ReadFile(path); string(after) != broken {
		t.Error("the broken file changed")
	}
}

func TestServer(t *testing.T) {
	for typed, want := range map[string]string{
		"": "", " tv.example ": "https://tv.example", "tv.example/jellyfin/": "https://tv.example/jellyfin",
		"https://tv.example/web/#/home?a=b": "https://tv.example", "https://tv.example/web": "https://tv.example",
		"192.168.1.10:8096": "http://192.168.1.10:8096", "nas:8096": "http://nas:8096",
		"http://nas:8096/": "http://nas:8096", "https://tv.example/website": "https://tv.example/website",
	} {
		if got, err := Server(typed); got != want || err != nil {
			t.Errorf("Server(%q) = %q, %v", typed, got, err)
		}
	}
	if _, err := Server("http://tv.example"); err == nil {
		t.Error("clear text accepted over the Internet")
	}
}

func TestServerAddress(t *testing.T) {
	for address, valid := range map[string]bool{
		"https://tv.example": true, "https://tv.example/jellyfin/": true, "http://localhost:8096": true,
		"http://192.168.1.10:8096": true, "http://[::1]:8096": true, "http://nas:8096": true, "http://nas.local:8096": true,
		"http://tv.example": false, "http://8.8.8.8": false, "ftp://nas": false, "nas:8096": false,
		"https://user:pw@tv.example": false, "https://tv.example/?a=b": false, "https://": false,
	} {
		if err := checkServer(address); (err == nil) != valid {
			t.Errorf("%s: %v", address, err)
		}
	}
}
