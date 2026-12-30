package extras

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCastIsUnpackedWhole(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uxplay")
	e, client := served(t, "", "bin/uxplay.exe", "lib/gstreamer-1.0/a.dll", "README.txt")
	e.whole = true
	if err := e.unpack(context.Background(), client, dir, CastVersion, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "lib", "gstreamer-1.0", "a.dll")); string(got) != "lib/gstreamer-1.0/a.dll" {
		t.Errorf("a.dll = %q", got)
	}
	if !CastInstalled(dir) {
		t.Error("not recognised")
	}
	if err := os.Remove(filepath.Join(dir, CastProgram)); err != nil || CastInstalled(dir) {
		t.Error("nothing to run, but installed")
	}
}

func TestCastRefusesBadZips(t *testing.T) {
	for _, name := range []string{"../evil.exe", "/evil.exe", `..\evil.exe`, "bin/../../evil.exe"} {
		parent := t.TempDir()
		e, client := served(t, "", "bin/uxplay.exe", name)
		e.whole = true
		if e.unpack(context.Background(), client, filepath.Join(parent, "uxplay"), "1", nil) == nil {
			t.Errorf("%s: accepted", name)
		}
		if list, _ := os.ReadDir(parent); len(list) != 0 {
			t.Errorf("%s: left %v", name, list)
		}
	}
}
