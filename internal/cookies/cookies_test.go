package cookies

import (
	"os"
	"path/filepath"
	"testing"

	"tivilauncher/internal/browser"
)

func TestPut(t *testing.T) {
	programs := t.TempDir()
	if err := Remove(programs); err != nil {
		t.Error("nothing to remove:", err)
	}
	for range 2 {
		if err := Put(programs); err != nil {
			t.Fatal(err)
		}
	}
	dir := browser.CookieExtension(programs)
	if dir == "" {
		t.Fatal("the browser does not find it")
	}
	if _, err := os.Stat(filepath.Join(dir, "LICENSE")); err != nil {
		t.Error(err)
	}
	// Damaged, or of another version.
	worker := filepath.Join(dir, "background.bundle.js")
	if err := os.WriteFile(worker, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Put(programs); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(worker); err != nil || len(data) < 1000 {
		t.Error("not repaired", err)
	}
	if err := Remove(programs); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(programs); err != nil || len(left) > 0 {
		t.Error("left", left, err)
	}
}
