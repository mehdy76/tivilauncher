package folders

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	for want, get := range map[string]func() (string, error){".config": Config, ".local/share": Data} {
		if got, err := get(); err != nil || got != filepath.Join(home, want) {
			t.Errorf("%s: %s, %v", want, got, err)
		}
	}
	t.Setenv("XDG_DATA_HOME", "relative")
	if _, err := Data(); err == nil {
		t.Error("accepted a relative folder")
	}
	t.Setenv("XDG_RUNTIME_DIR", "")
	if _, err := Runtime(); err == nil {
		t.Error("a runtime folder without $XDG_RUNTIME_DIR")
	}
	t.Setenv("XDG_RUNTIME_DIR", home)
	dir, err := Runtime()
	if info, statErr := os.Stat(dir); err != nil || statErr != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("runtime: %s, %v, %v", dir, err, statErr)
	}
}
