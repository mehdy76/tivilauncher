package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPhotoFolders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	folders := []string{`D:\Photos`, `\\nas\partage\Vacances`}
	change := func(f []string) error {
		return EditLauncher(path, func(l *Launcher) error { l.Photos.Folders = f; return nil })
	}
	if err := change(folders); err != nil {
		t.Fatal(err)
	}
	l, err := LoadLauncher(path)
	if err != nil || !slices.Equal(l.Photos.Folders, folders) {
		t.Fatal(l.Photos, err)
	}
	for _, bad := range []string{"", "Photos", `..\Photos`, `\Photos`} {
		if change([]string{bad}) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	// Without a folder, nothing is written that older versions would refuse.
	if err := change(nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "photos") {
		t.Errorf("%s", data)
	}
}

// A list saved before the photos gets their tile at its end.
func TestPhotosTileIsAdded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	old := `{"version":1,"apps":[{"id":"twitch","name":"Twitch","view":"twitch","hue":1}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(l.Apps, func(a App) bool { return a.View == ViewPhotos }) {
		t.Errorf("%+v", l.Apps)
	}
}
