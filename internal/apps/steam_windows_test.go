package apps

import (
	"path/filepath"
	"testing"

	"tivilauncher/internal/config"
)

func TestBigPicture(t *testing.T) {
	for _, c := range []struct {
		title       string
		fills, want bool
	}{
		{"Steam Big Picture Mode", true, true},
		{"Steam Big Picture Mode", false, true}, // in a corner
		{"Mode Big\u00a0Picture de Steam", false, true},
		{"Steam Big-Picture-Modus", false, true},
		{"Steam 大屏幕模式", true, true},
		{"Steam", false, false},
		{"Steam", true, false}, // maximised, without a taskbar
		{"Connexion à Steam", false, false},
	} {
		if got := isBigPicture(c.title, c.fills); got != c.want {
			t.Errorf("%q, fills %v: %v", c.title, c.fills, got)
		}
	}
}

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

func TestPartOfSteam(t *testing.T) {
	const steam = `C:\Program Files (x86)\Steam\steam.exe`
	for image, want := range map[string]bool{
		steam: true,
		`c:\program files (x86)\steam\gameoverlayui64.exe`:            true,
		`C:\Program Files (x86)\Steam\steamapps\common\Game\game.exe`: false,
		`D:\Emulator\emulator.exe`:                                    false,
	} {
		if got := partOfSteam(image, steam); got != want {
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
	if steamPID(app) != 0 || newSystem().busy(app) || newSystem().game(app) != 0 || newSystem().find(app) != 0 || newSystem().prompt(app) != 0 {
		t.Error("runs")
	}
}
