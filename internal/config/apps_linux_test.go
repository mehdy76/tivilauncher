package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExpand(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin)
	t.Setenv("WHERE", bin)
	program := filepath.Join(bin, "tool")
	if err := os.WriteFile(program, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	for exe, want := range map[string]string{
		"tool": program, "$WHERE/tool": program, "${WHERE}/tool": program, "~/a b/x": filepath.Join(home, "a b/x"),
		"/opt/x": "/opt/x", "/a/$NOT_SET_ANYWHERE": "/a/${NOT_SET_ANYWHERE}", "/x; rm -rf y": "/x; rm -rf y",
	} {
		if got, err := Expand(exe); got != want || err != nil {
			t.Errorf("%q = %q, %v", exe, got, err)
		}
	}
	for _, exe := range []string{"", "missing", "./tool", "a/tool", "$NOT_SET_ANYWHERE"} {
		if got, err := Expand(exe); err == nil {
			t.Errorf("%q = %q", exe, got)
		}
	}
}

func TestDefaultApps(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	exports := filepath.Join(home, ".local/share/flatpak/exports/bin")
	if err := os.MkdirAll(exports, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(exports, youtubeID), []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	// What the PC of the tests has installed comes first.
	if exe := youtubeApp().Exe; !isVacuumTube(exe) {
		t.Errorf("youtube: %s", exe)
	}
	if !steamApp().Steam() || (App{Exe: "/opt/notsteam"}).Steam() || !(App{Exe: "/snap/bin/steam"}).Steam() {
		t.Error("Steam is not told apart")
	}
	l, err := ParseLauncher([]byte(`{"version":1}`))
	if err != nil || len(l.Apps) < 4 {
		t.Errorf("%d apps, %v", len(l.Apps), err)
	}
}
