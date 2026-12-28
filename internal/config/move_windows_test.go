package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoveOld(t *testing.T) {
	parent := t.TempDir()
	if err := moveOld(parent); err != nil {
		t.Fatalf("nothing to move: %v", err)
	}
	write := func(dir, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(parent, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(parent, dir, "a"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		data, _ := os.ReadFile(filepath.Join(parent, "TiviLauncher", "a"))
		return string(data)
	}
	// The log may already be there.
	if err := os.MkdirAll(filepath.Join(parent, "TiviLauncher", "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(oldName, "first")
	if err := moveOld(parent); err != nil || read() != "first" {
		t.Errorf("not moved: %q, %v", read(), err)
	}
	write(oldName, "second")
	if err := moveOld(parent); err != nil || read() != "first" {
		t.Errorf("newer files replaced: %q, %v", read(), err)
	}
}
