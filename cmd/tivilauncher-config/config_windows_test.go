package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/secret"
)

func TestSaveKeepsWhatThePageDoesNotShow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	before := `{"version":1,"jellyfin":{"url":"https://tv.example","device":"salon"},"startup":[{"exe":"a.exe","args":["--x","two words","q\"uote"]}]}`
	if err := os.WriteFile(path, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	want, err := config.LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	if refused := save(path, Settings{}, fromLauncher(want)); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	if got, err := config.LoadLauncher(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v, %v\nwant %+v", got, err, want)
	}
}

func TestSaveRefuses(t *testing.T) {
	for want, change := range map[string]func(*Settings){
		"":            func(s *Settings) { s.Server = "tv.example/web/index.html"; s.Apps[0].Hidden = true },
		fieldServer:   func(s *Settings) { s.Server = "http://tv.example" },
		fieldClientID: func(s *Settings) { s.ClientID = "a b" },
		fieldApps:     func(s *Settings) { s.Apps[1].Name = " " },
		fieldStartup:  func(s *Settings) { s.Startup = []Program{{}} },
		fieldModel:    func(s *Settings) { s.Assistant.Model = "a model" },
		fieldFile:     func(s *Settings) { s.UI.Theme = "../x" },
	} {
		path := filepath.Join(t.TempDir(), "launcher.json")
		s := fromLauncher(config.DefaultLauncher())
		change(&s)
		if got := save(path, fromLauncher(config.DefaultLauncher()), s); got != want {
			t.Errorf("refused %q, want %q", got, want)
		}
		if _, err := os.Stat(path); (err == nil) != (want == "") {
			t.Errorf("%q: file written: %v", want, err == nil)
		}
	}
	s := fromLauncher(config.DefaultLauncher())
	for i := range s.Apps {
		s.Apps[i].Hidden = true
	}
	if got := save(filepath.Join(t.TempDir(), "l.json"), Settings{}, s); got != fieldApps {
		t.Errorf("an empty home screen gave %q", got)
	}
}

func TestSaveKeepsWhatTheTVChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	last := fromLauncher(config.DefaultLauncher())
	if err := config.EditLauncher(path, func(l *config.Launcher) error {
		l.Jellyfin.URL, l.UI.Theme, l.Apps[0].Hidden = "https://tv.example", "graphite", true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s := fromLauncher(config.DefaultLauncher())
	s.Chat, s.Apps[1].Name = true, "Films"
	if refused := save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if err != nil || got.Jellyfin.URL == "" || got.UI.Theme != "graphite" || !got.Apps[0].Hidden {
		t.Errorf("undid the TV: %+v, %v", got, err)
	}
	if !got.Twitch.Chat || got.Apps[1].Name != "Films" {
		t.Errorf("lost the change: %+v", got)
	}
}

func TestSaveWritesTheKeyboardAndTheAssistant(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	last := fromLauncher(config.DefaultLauncher())
	s := last
	s.UI.Keyboard = "abc"
	s.Assistant = config.Assistant{Engine: config.EngineClaude, Model: " qwen3.5:4b ", ClaudeModel: "claude-sonnet-5-6"}
	if refused := save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	want := config.Assistant{Engine: config.EngineClaude, Model: "qwen3.5:4b", ClaudeModel: "claude-sonnet-5-6"}
	if err != nil || got.UI.Keyboard != "abc" || got.Assistant != want {
		t.Errorf("got %+v, %+v, %v", got.UI, got.Assistant, err)
	}
}

func TestClaudeKeyStaysOnThisSide(t *testing.T) {
	dir := t.TempDir()
	c := &Config{path: filepath.Join(dir, "launcher.json"), key: secret.File(filepath.Join(dir, "claude.key"))}
	for _, key := range []string{"", "short", "two words here", "cl\u00e9-secr\u00e8te"} {
		if got := c.SaveClaudeKey(key); got != keyInvalid {
			t.Errorf("%q gave %q", key, got)
		}
	}
	const key = "sk-fake-0123456789"
	if got := c.SaveClaudeKey(" " + key + "\n"); got != "" {
		t.Fatalf("refused %q", got)
	}
	if kept, err := c.key.Load(); err != nil || string(kept) != key {
		t.Errorf("kept %q, %v", kept, err)
	}
	state := c.State()
	page, err := json.Marshal(state)
	if err != nil || !state.ClaudeKey || bytes.Contains(page, []byte(key)) {
		t.Errorf("state %s, %v", page, err)
	}
	if refused := c.Save(state.Settings).Refused; refused != "" {
		t.Fatalf("refused %q", refused)
	}
	if file, err := os.ReadFile(c.path); err == nil && bytes.Contains(file, []byte(key)) {
		t.Error("the key is in the settings")
	}
	if !c.ForgetClaudeKey() || c.State().ClaudeKey || !c.ForgetClaudeKey() {
		t.Error("the key was not forgotten")
	}
}

func TestYouTubeSecretStaysOnThisSide(t *testing.T) {
	dir := t.TempDir()
	c := &Config{path: filepath.Join(dir, "launcher.json"), key: secret.File(filepath.Join(dir, "k")), google: secret.File(filepath.Join(dir, "g"))}
	const id, code = "123-abc.apps.googleusercontent.com", "GOCSPX-fake"
	for _, wrong := range [][2]string{{"", ""}, {id, ""}, {"123-abc", code}, {id, "two words"}} {
		if got := c.SaveYouTube(wrong[0], wrong[1]); got != keyInvalid {
			t.Errorf("%q gave %q", wrong, got)
		}
	}
	if got := c.SaveYouTube(" "+id+" ", code+"\n"); got != "" {
		t.Fatalf("refused %q", got)
	}
	state := c.State()
	page, err := json.Marshal(state)
	if err != nil || !state.YouTube || bytes.Contains(page, []byte(code)) {
		t.Errorf("state %s, %v", page, err)
	}
	if !c.ForgetYouTube() || c.State().YouTube {
		t.Error("not forgotten")
	}
}

func TestPinnedSiteIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	if err := config.EditLauncher(path, func(l *config.Launcher) error {
		l.Apps = append(l.Apps, config.App{ID: "site-arte-tv", Name: "Arte", URL: "https://www.arte.tv/", Hue: 91})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	before, err := config.LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	last := fromLauncher(before)
	if slices.Contains(missing(last), "site-arte-tv") {
		t.Error("a site has no program to miss")
	}
	s := fromLauncher(before)
	s.Apps[len(s.Apps)-1].Name = "Arte TV"
	s.Apps[0], s.Apps[len(s.Apps)-1] = s.Apps[len(s.Apps)-1], s.Apps[0]
	if refused := save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if err != nil || got.Apps[0].URL != "https://www.arte.tv/" || got.Apps[0].Name != "Arte TV" {
		t.Errorf("%+v, %v", got.Apps, err)
	}
}

func TestSavePhotoFolders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	last := fromLauncher(config.DefaultLauncher())
	s := fromLauncher(config.DefaultLauncher())
	// As pasted from the Explorer, twice.
	s.Photos = []string{`"D:\Photos\"`, ` \\nas\partage\Vacances `, `D:\Photos`, ""}
	if refused := save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if want := []string{`D:\Photos`, `\\nas\partage\Vacances`}; err != nil || !slices.Equal(got.Photos.Folders, want) {
		t.Errorf("%q, %v", got.Photos.Folders, err)
	}
	s.Photos = []string{"Photos"}
	if refused := save(path, last, s); refused != fieldPhotos {
		t.Errorf("refused %q", refused)
	}
}
