package update

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNotes(t *testing.T) {
	notes, err := ParseNotes("# TiviLauncher 1.2.0\r\n\r\n## Français\r\n\r\n- Un explorateur\r\n  de fichiers\r\n- Deux\r\n\r\n## English\r\n- One\r\n")
	want := Notes{"fr": {"Un explorateur de fichiers", "Deux"}, "en": {"One"}}
	if err != nil || !reflect.DeepEqual(notes, want) {
		t.Fatalf("%q, %v", notes, err)
	}
	for _, text := range []string{"", "## Français\n- Un\n", "## Français\nUn\n## English\n- One\n", "- Un\n- One\n"} {
		if notes, err := ParseNotes(text); err == nil {
			t.Errorf("%q accepted: %v", text, notes)
		}
	}

	public, private, _ := ed25519.GenerateKey(nil)
	other, _, _ := ed25519.GenerateKey(nil)
	data, err := SignNotes("1.2.0", notes, private)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := readNotes(data, "1.2.0", public); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v, %v", got, err)
	}
	for name, read := range map[string]func() (Notes, error){
		"another version": func() (Notes, error) { return readNotes(data, "1.3.0", public) },
		"another key":     func() (Notes, error) { return readNotes(data, "1.2.0", other) },
		"no key":          func() (Notes, error) { return readNotes(data, "1.2.0", nil) },
		"not JSON":        func() (Notes, error) { return readNotes([]byte("x"), "1.2.0", public) },
	} {
		if got, err := read(); err == nil {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Each release has notes that the TV can read.
func TestNotesOfTheReleases(t *testing.T) {
	files, err := filepath.Glob("../../docs/releases/*.md")
	if err != nil || len(files) == 0 {
		t.Fatalf("no release notes: %v", err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ParseNotes(string(text)); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
}
