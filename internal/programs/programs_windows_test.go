package programs

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDirIgnoresTheEnvironment(t *testing.T) {
	t.Setenv("ProgramFiles", `C:\Users\Public`)
	dir, err := Dir()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(dir, "Public") || filepath.Base(dir) != "TiviLauncher" {
		t.Errorf("dir = %s", dir)
	}
}
