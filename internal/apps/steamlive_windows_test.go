package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/config"
)

// TestLiveSteam plays Steam, a game and a video with windows of its own, transparent and
// without the focus. Steam itself is left alone:
//
//	$env:APPS_LIVE = "1"; go test -v -run LiveSteam ./internal/apps
func TestLiveSteam(t *testing.T) {
	if os.Getenv("APPS_LIVE") == "" {
		t.Skip("set APPS_LIVE to run it")
	}
	dir := t.TempDir()
	steam := config.App{ID: "steam", Exe: filepath.Join(dir, "Steam", "steam.exe")}
	player := config.App{ID: "player", Exe: filepath.Join(dir, "player.exe")}
	helper := filepath.Join(dir, "Steam", "bin", steamHelper)
	game := filepath.Join(dir, "Library", "steamapps", "common", "Game", "game.exe")
	copyTo := func(path string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		copyProgram(t, path)
	}
	copyTo(steam.Exe) // never started
	front := windows.GetForegroundWindow()
	start := func(path string, find func() window) window {
		t.Helper()
		copyTo(path)
		command := exec.Command(path)
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
		if !wait(func() bool { return find() != 0 }, 5*time.Second) {
			t.Fatalf("no window of %s", filepath.Base(path))
		}
		return find()
	}
	sys := windowsSystem{}
	check := func(what string, ok bool) {
		t.Helper()
		if !ok {
			t.Error(what)
		}
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Error(err)
		}
		time.Sleep(100 * time.Millisecond) // some calls do not wait
	}

	main := start(helper, func() window {
		// Small until something makes it fill the screen, as Steam does.
		for _, w := range steamWindows(steam) {
			return window(w)
		}
		return 0
	})
	check("a small window with another title is not Big Picture", sys.find(steam) == 0)
	do(Cover(uintptr(main)))
	check("Big Picture is not found", sys.find(steam) == main)
	do(sys.place(main, TopLeft))
	check("Big Picture is lost in a corner", sys.find(steam) == main && sys.prompt(steam) == 0)
	do(sys.place(main, Full))

	video := start(player.Exe, func() window { return sys.find(player) })
	do(sys.place(video, BottomRight))
	do(sys.place(main, Full))
	check("Big Picture hides the corner", above(uintptr(video), uintptr(main)) && !hidden(uintptr(video)))

	// As SDL does when Steam or a game shows its window again: no longer above.
	do(setPos(uintptr(video), hwndNoTopmost, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate))
	do(setPos(uintptr(main), hwndTop, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate))
	check("the corner should be hidden", !sys.strays(video, BottomRight) && hidden(uintptr(video)))
	do(KeepOnTop(uintptr(video)))
	check("the corner stays hidden by Big Picture", Topmost(uintptr(video)) && above(uintptr(video), uintptr(main)))

	play := start(game, func() window { return gameWindow(steam) })
	check("Big Picture is taken for the game", play != main)
	// In full screen, above everything.
	screen, _ := screenOf(uintptr(play))
	do(setPos(uintptr(play), hwndTop, screen, swpNoActivate|swpNoZOrder))
	do(OnTop(uintptr(play)))
	check("the corner should be hidden by the game", hidden(uintptr(video)))
	do(KeepOnTop(uintptr(video)))
	check("the corner stays hidden by the game", above(uintptr(video), uintptr(play)))
	do(sys.place(video, Full))
	do(sys.place(video, TopRight))
	check("a new corner goes below the game", above(uintptr(video), uintptr(play)))

	// What the launcher did, and what it does, to give the screen to Steam.
	do(setPos(uintptr(play), hwndNoTopmost, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate))
	do(sys.place(main, Full))
	check("placing Big Picture alone should hide the game", above(uintptr(main), uintptr(play)))
	do(sys.lift(play))
	check("the game stays behind Big Picture", above(uintptr(play), uintptr(main)) && rect(uintptr(play)) == screen && above(uintptr(video), uintptr(play)))
	do(setPos(uintptr(play), hwndTopmost, windows.Rect{}, swpNoMove|swpNoSize|swpNoActivate))
	do(sys.sink(play))
	check("the game stays above", !Topmost(uintptr(play)) && above(uintptr(main), uintptr(play)))

	check("the focus moved", windows.GetForegroundWindow() == front)
}
