package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/preferences"
	"tivilauncher/internal/shell"
)

func TestAppsChangeAtOnce(t *testing.T) {
	l := testLauncher(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	before := len(l.Snapshot().Settings.Apps)
	for range 2 { // two programs with the same name
		if refused := l.AddApp(preferences.App{ID: "kodi", Name: " Kodi ", Exe: exe, Args: `-fs "two words"`, Hue: 12}); refused != "" {
			t.Fatalf("refused %q", refused)
		}
	}
	// The window of the PC adds one meanwhile.
	if err := config.EditLauncher(l.configPath, func(c *config.Launcher) error {
		c.Apps = append(c.Apps, config.App{ID: "pc", Name: "PC", Exe: "pc.exe"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for field, value := range map[string]string{"name": "Films", "hue": "200", "args": "--tv", "exe": exe} {
		if refused := l.ChangeApp("kodi-2", field, value); refused != "" {
			t.Errorf("%s refused %q", field, refused)
		}
	}
	for field, value := range map[string]string{"name": " ", "hue": "360", "exe": "", "view": "news"} {
		if refused := l.ChangeApp("kodi-2", field, value); refused != changeInvalid {
			t.Errorf("%s gave %q", field, refused)
		}
	}
	if l.ChangeApp("twitch", "exe", exe) != changeInvalid || l.RemoveApp("twitch") != changeInvalid || l.RemoveApp("x") != changeInvalid {
		t.Error("a built-in screen became a program, or went away")
	}
	snapshot := l.Snapshot()
	shown := slices.IndexFunc(snapshot.Apps, func(a AppView) bool { return a.ID == "kodi-2" && a.Name == "Films" && a.Hue == 200 })
	if shown < 0 || len(snapshot.Settings.Apps) != before+2 || !snapshot.Settings.Apps[before+1].Installed {
		t.Errorf("%+v", snapshot.Settings.Apps)
	}
	if l.apps.Exe("kodi-2") != exe {
		t.Error("the new program cannot start")
	}
	if refused := l.RemoveApp("kodi"); refused != "" || l.apps.Exe("kodi") != "" {
		t.Errorf("not removed: %q", refused)
	}
	if refused := l.SortApps([]string{"kodi-2", "twitch"}); refused != "" || l.appList()[0].ID != "kodi-2" || l.appList()[1].ID != "twitch" {
		t.Errorf("not sorted: %q", refused)
	}
	saved, err := config.LoadLauncher(l.configPath)
	if err != nil || saved.Apps[0].ID != "kodi-2" || !slices.Equal(saved.Apps[0].Args, []string{"--tv"}) ||
		!slices.ContainsFunc(saved.Apps, func(a config.App) bool { return a.ID == "pc" }) {
		t.Errorf("saved %+v, %v", saved.Apps, err)
	}
	page, err := json.Marshal(snapshot)
	if err != nil || bytes.Contains(page, []byte(filepath.Base(exe))) {
		t.Error("the snapshot, which phones share, names a program of the PC")
	}
}

func TestLastAppIsNotRemoved(t *testing.T) {
	l := testLauncher(t)
	if refused := l.AddApp(preferences.App{ID: "kodi", Name: "Kodi", Exe: "kodi.exe"}); refused != "" {
		t.Fatal(refused)
	}
	for _, app := range l.appList() {
		if app.ID != "kodi" {
			if err := l.SetAppHidden(app.ID, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	if refused := l.RemoveApp("kodi"); refused != changeLast || l.apps.Exe("kodi") == "" {
		t.Errorf("gave %q", refused)
	}
}

func TestStartupAndPhotoFolders(t *testing.T) {
	l := testLauncher(t)
	a, b := preferences.Program{Exe: `C:\a.exe`, Args: `"two words"`}, preferences.Program{Exe: `C:\b.exe`}
	none := preferences.Program{}
	for _, step := range []struct {
		from, to preferences.Program
		want     string
	}{{none, a, ""}, {a, b, ""}, {a, none, changeInvalid}, {none, a, ""}, {b, none, ""}} {
		if got := l.ChangeStartup(step.from, step.to); got != step.want {
			t.Errorf("%+v gave %q", step, got)
		}
	}
	if s := l.PCSettings(); !slices.Equal(s.Startup, []preferences.Program{a}) || s.Pending {
		t.Errorf("%+v", s)
	}
	for _, step := range [][3]string{{"", `"D:\Photos\"`, ""}, {"", `D:\Photos`, ""}, {"", "Photos", changeInvalid}, {"", `\\nas\share`, ""}, {`D:\Photos`, "", ""}, {`D:\x`, "", changeInvalid}} {
		if got := l.ChangePhotoFolder(step[0], step[1]); got != step[2] {
			t.Errorf("%q gave %q", step, got)
		}
	}
	s := l.PCSettings()
	saved, err := config.LoadLauncher(l.configPath)
	if want := []string{`\\nas\share`}; err != nil || !slices.Equal(s.Photos, want) || !slices.Equal(saved.Photos.Folders, want) || !s.Pending {
		t.Errorf("%+v, saved %q, %v", s, saved.Photos.Folders, err)
	}
	if l.configChanged() {
		t.Error("the launcher would start again without asking")
	}
}

func TestSecretsStayOnThisSide(t *testing.T) {
	l := testLauncher(t)
	const key, id, code = "sk-fake-0123456789", "123-abc.apps.googleusercontent.com", "GOCSPX-fake"
	if l.SaveKey("claude", "short") != preferences.SecretInvalid || l.SaveKey("claude", key) != "" ||
		l.SaveYouTubeClient(id, "") != preferences.SecretInvalid || l.SaveYouTubeClient(id, code) != "" ||
		l.SetTwitchClient("a b") != changeInvalid || l.SetTwitchClient("abc123") != "" {
		t.Error("wrong answers")
	}
	s := l.PCSettings()
	page, err := json.Marshal([]any{s, l.Snapshot()})
	if err != nil || !s.Keys["claude"] || s.Keys["groq"] || !s.YouTube || s.ClientID != "abc123" || !s.Pending || bytes.Contains(page, []byte(key)) || bytes.Contains(page, []byte(code)) {
		t.Errorf("%s, %v", page, err)
	}
	if !l.ForgetKey("claude") || !l.ForgetYouTubeClient() || l.PCSettings().Keys["claude"] || l.PCSettings().YouTube {
		t.Error("not forgotten")
	}
}

func TestResetPutsTheFileAside(t *testing.T) {
	l := testLauncher(t)
	code := -1
	l.quit = func(c int) { code = c }
	if err := os.WriteFile(l.configPath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if refused := l.ChangeStartup(preferences.Program{}, preferences.Program{Exe: "a.exe"}); refused != changeUnsaved || len(l.PCSettings().Startup) != 0 {
		t.Errorf("a broken file gave %q", refused)
	}
	if refused := l.ResetSettings(); refused != "" || code != shell.ExitRestart {
		t.Errorf("gave %q, exit code %d", refused, code)
	}
	kept, _ := filepath.Glob(filepath.Join(filepath.Dir(l.configPath), "launcher-*.json"))
	if _, err := os.Stat(l.configPath); err == nil || len(kept) != 1 {
		t.Errorf("kept %q", kept)
	}
	if refused := l.ResetSettings(); refused != "" {
		t.Errorf("without a file, %q", refused)
	}
}
