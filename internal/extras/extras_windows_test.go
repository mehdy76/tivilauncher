package extras

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/config"
)

func TestRunExitCodes(t *testing.T) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	for code, works := range map[string]bool{"0": true, "3010": true, "1602": false} {
		err := run(context.Background(), filepath.Join(system, "cmd.exe"), []string{"/c", "exit", code})
		if (err == nil) != works {
			t.Errorf("exit code %s: err = %v", code, err)
		}
	}
}

// The setup finds out with the default settings whether they are installed.
func TestExtrasAreDefaultApplications(t *testing.T) {
	for _, e := range []Extra{VacuumTube, Jellyfin} {
		if !slices.ContainsFunc(config.DefaultLauncher().Apps, func(a config.App) bool { return a.ID == e.ID && a.Exe != "" }) {
			t.Errorf("%s: no application %q", e.Name, e.ID)
		}
	}
}
