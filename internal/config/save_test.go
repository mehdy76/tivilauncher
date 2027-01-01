package config

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEditSaver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	choose := func(saver string, delay int) error {
		return EditLauncher(path, func(l *Launcher) error {
			l.UI.Saver, l.UI.SaverDelay = saver, delay
			return nil
		})
	}
	// Left out, older versions still read the file.
	if err := choose("", 0); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), "saver") {
		t.Errorf("written %s, %v", data, err)
	}
	if err := choose("dvd", 10); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadLauncher(path); err != nil || got.UI.Saver != "dvd" || got.UI.SaverDelay != 10 {
		t.Errorf("read %+v, %v", got.UI, err)
	}
	if choose("../x", 10) == nil || choose("dvd", 31) == nil || choose("dvd", -1) == nil {
		t.Error("accepted an invalid choice")
	}
}

func TestEditMotion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	choose := func(motion string) error {
		return EditLauncher(path, func(l *Launcher) error {
			l.UI.Motion = motion
			return nil
		})
	}
	// Left out, older versions still read the file.
	if err := choose(""); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), "motion") {
		t.Errorf("written %s, %v", data, err)
	}
	if err := choose("full"); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadLauncher(path); err != nil || got.UI.Motion != "full" {
		t.Errorf("read %+v, %v", got.UI, err)
	}
	if choose("../x") == nil {
		t.Error("accepted an invalid choice")
	}
}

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
	if edit(func(l *Launcher) { l.UI.Theme = "../x" }) == nil || edit(func(l *Launcher) {
		for i := range l.Apps {
			l.Apps[i].Hidden = true
		}
	}) == nil {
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

func TestNewViews(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	load := func(apps string) []App {
		t.Helper()
		if err := os.WriteFile(path, []byte(`{"version":1,"apps":[`+apps+`]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := LoadLauncher(path)
		if err != nil {
			t.Fatal(err)
		}
		return l.Apps
	}
	if got := load(`{"id":"a","name":"A","exe":"a"}`); got[0].ID != "a" || len(got) != 4+len(newViews) { // and Steam, TikTok, Instagram
		t.Errorf("an old list became %+v", got)
	}
	got := load(`{"id":"a","name":"A","exe":"a"},{"id":"sky","name":"Sky","view":"weather","hidden":true}`)
	if len(got) != 4+len(newViews) || !got[1].Hidden {
		t.Errorf("a hidden screen came back: %+v", got)
	}
	// Pinned by the user before it came with the launcher.
	got = load(`{"id":"site-1","name":"TT","url":"https://www.tiktok.com/"}`)
	if slices.ContainsFunc(got, func(a App) bool { return a.ID == "tiktok" }) || !slices.ContainsFunc(got, BuiltInSite) || BuiltInSite(got[0]) {
		t.Errorf("TikTok is there twice: %+v", got)
	}
}
