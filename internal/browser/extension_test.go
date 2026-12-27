package browser

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCookieExtension(t *testing.T) {
	programs := t.TempDir()
	if got := CookieExtension(programs); got != "" {
		t.Errorf("found %q", got)
	}
	folder := filepath.Join(programs, "extensions", "cookies")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := CookieExtension(programs); got != "" {
		t.Errorf("found %q without a manifest", got)
	}
	if err := os.WriteFile(filepath.Join(folder, "manifest.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := CookieExtension(programs); got != folder {
		t.Errorf("found %q", got)
	}
}
