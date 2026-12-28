package apps

import (
	"path/filepath"
	"testing"

	"tivilauncher/internal/config"
)

// steamExe is one that config.App.Steam knows, for the tests that all systems share.
const steamExe = `C:\Steam\steam.exe`

func TestOfSteam(t *testing.T) {
	const steam = `C:\Program Files (x86)\Steam\steam.exe`
	for image, want := range map[string]bool{
		steam: true,
		`c:\program files (x86)\steam\bin\cef\cef.win64\steamwebhelper.exe`:    true,
		`C:\Program Files (x86)\Steam\steamapps\common\Game\game.exe`:          false,
		`C:\Program Files (x86)\Steam Other\steamwebhelper.exe`:                false,
		`C:\Program Files (x86)\Steam\bin\cef\cef.win64\notsteamwebhelper.exe`: false,
	} {
		if got := ofSteam(image, steam); got != want {
			t.Errorf("%s: %v", image, got)
		}
	}
}

func TestSteamWhereItIs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "steam.exe")
	copyProgram(t, path)
	app := config.App{ID: "steam", Exe: path}
	if exePath(app) != path || !Installed(app) {
		t.Errorf("found at %s", exePath(app))
	}
	// Whatever Steam says on this PC, it does not run from there.
	if steamPID(app) != 0 || newSystem().busy(app) || newSystem().find(app) != 0 || newSystem().prompt(app) != 0 {
		t.Error("runs")
	}
}
