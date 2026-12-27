package apps

import (
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"tivilauncher/internal/config"
	"tivilauncher/internal/sound"
)

// Steam is not like the other applications: another program, steamwebhelper.exe, draws
// its windows, Big Picture is only one of them, and steam.exe goes on without any.

const (
	steamKey    = `Software\Valve\Steam`
	steamHelper = "steamwebhelper.exe"
	// steamDesktop is the title of the usual window of Steam, in every language.
	steamDesktop = "Steam"
)

// bigPictureProperty is on the window of Big Picture once it was told from the others:
// in a corner, it no longer fills the screen, and some languages translate its name.
var bigPictureProperty = windows.StringToUTF16Ptr("TiviLauncher.BigPicture")

// steamPath returns where Steam says it is, when it is not where path tells.
func steamPath(path string) string {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, steamKey, registry.QUERY_VALUE)
	if err != nil {
		return path
	}
	defer key.Close()
	found, _, err := key.GetStringValue("SteamExe")
	if err != nil || !(config.App{Exe: filepath.Clean(found)}).Steam() {
		return path
	}
	return filepath.Clean(found)
}

// steamNumber reads what Steam tells about itself, 0 when it does not.
func steamNumber(path, name string) uint32 {
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return 0
	}
	defer key.Close()
	n, _, err := key.GetIntegerValue(name)
	if err != nil {
		return 0
	}
	return uint32(n)
}

// steamPID returns the process of Steam, 0 when it does not run. The registry keeps the
// last one, whose number may belong to another program by now.
func steamPID(app config.App) uint32 {
	pid := steamNumber(steamKey+`\ActiveProcess`, "pid")
	if pid == 0 {
		return 0
	}
	if image, err := imagePath(pid); err != nil || !strings.EqualFold(image, exePath(app)) {
		return 0
	}
	return pid
}

// busy reports whether Steam runs a game, which may hide Big Picture.
func (windowsSystem) busy(app config.App) bool {
	return app.Steam() && steamNumber(steamKey, "RunningAppID") != 0 && steamPID(app) != 0
}

// prompt returns a window of Steam that waits for the user before Big Picture shows,
// such as the one to sign in.
func (windowsSystem) prompt(app config.App) window {
	if !app.Steam() {
		return 0
	}
	for _, w := range steamWindows(app) {
		title := titleOf(w)
		if title != "" && title != steamDesktop && !knownBigPicture(w) && !isBigPicture(title, fillsScreen(w)) {
			return window(w)
		}
	}
	return 0
}

// bigPicture returns the window of Big Picture, 0 when it does not show.
func bigPicture(app config.App) window {
	for _, w := range steamWindows(app) {
		if knownBigPicture(w) {
			return window(w)
		}
		if isBigPicture(titleOf(w), fillsScreen(w)) {
			_, _, _ = procSetProp.Call(uintptr(w), uintptr(unsafe.Pointer(bigPictureProperty)), 1)
			return window(w)
		}
	}
	return 0
}

func knownBigPicture(w windows.HWND) bool {
	known, _, _ := procGetProp.Call(uintptr(w), uintptr(unsafe.Pointer(bigPictureProperty)))
	return known != 0
}

// game returns the window of the game that Steam runs, 0 when there is none.
func (s windowsSystem) game(app config.App) window {
	if !s.busy(app) {
		return 0
	}
	return gameWindow(app)
}

// gameWindow returns the highest window of the games of Steam.
func gameWindow(app config.App) window {
	steam := exePath(app)
	for _, w := range topLevelWindows() {
		if !isMainWindow(w) {
			continue
		}
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(w, &pid); err != nil {
			continue
		}
		if image, err := imagePath(pid); err == nil && !partOfSteam(image, steam) && sound.Belongs(pid, steam) {
			return window(w)
		}
	}
	return 0
}

// partOfSteam reports whether a program comes with Steam, unlike its games.
func partOfSteam(image, steam string) bool {
	folder := strings.ToLower(filepath.Dir(steam)) + `\`
	image = strings.ToLower(image)
	return strings.HasPrefix(image, folder) && !strings.HasPrefix(image, folder+`steamapps\`)
}

// isBigPicture tells Big Picture from the other windows of Steam. Most languages keep its
// name in the title, some with a hyphen or a no-break space. For the rest, it is the one
// that fills the screen, as the usual window can also do.
func isBigPicture(title string, fills bool) bool {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) })
	return strings.Contains(strings.Join(words, " "), "big picture") || fills && title != steamDesktop
}

func steamWindows(app config.App) []windows.HWND {
	return windowsWhere(math.MaxInt, func(image string) bool { return ofSteam(image, exePath(app)) })
}

// ofSteam reports whether a program is Steam, or the one that draws its windows, which is
// somewhere under its folder.
func ofSteam(image, steam string) bool {
	if strings.EqualFold(image, steam) {
		return true
	}
	folder := strings.ToLower(filepath.Dir(steam)) + `\`
	return strings.EqualFold(filepath.Base(image), steamHelper) && strings.HasPrefix(strings.ToLower(image), folder)
}

func titleOf(w windows.HWND) string {
	var text [256]uint16
	n, _, _ := procGetWindowText.Call(uintptr(w), uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)))
	return windows.UTF16ToString(text[:n])
}

func fillsScreen(w windows.HWND) bool {
	screen, err := screenOf(uintptr(w))
	return err == nil && near(rect(uintptr(w)), screen)
}

// stopSteam asks Steam to exit. Closing Big Picture would leave its usual window.
func stopSteam(app config.App) {
	if steamPID(app) == 0 {
		return // this would start it
	}
	command := exec.Command(exePath(app), "-shutdown")
	if command.Start() == nil {
		go func() { _ = command.Wait() }()
	}
}
