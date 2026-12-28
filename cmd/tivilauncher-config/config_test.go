package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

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
	s.Assistant = config.Assistant{Engine: config.EngineClaude, Model: " qwen3.5:4b ", ClaudeModel: "claude-sonnet-5-6", GroqModel: "openai/gpt-oss-20b"}
	if refused := save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	want := config.Assistant{Engine: config.EngineClaude, Model: "qwen3.5:4b", ClaudeModel: "claude-sonnet-5-6", GroqModel: "openai/gpt-oss-20b"}
	if err != nil || got.UI.Keyboard != "abc" || got.Assistant != want {
		t.Errorf("got %+v, %+v, %v", got.UI, got.Assistant, err)
	}
}

func TestKeyStaysOnThisSide(t *testing.T) {
	for _, engine := range keyed {
		t.Run(engine, func(t *testing.T) { testKey(t, engine) })
	}
	if c := (&Config{data: t.TempDir()}); c.SaveKey("../x", "sk-fake-0123456789") != keyInvalid || c.ForgetKey("../x") {
		t.Error("a key for an unknown engine")
	}
}

func testKey(t *testing.T, engine string) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir) // the key of internal/secret, on Linux
	c := &Config{path: filepath.Join(dir, "launcher.json"), data: dir}
	for _, key := range []string{"", "short", "two words here", "cl\u00e9-secr\u00e8te"} {
		if got := c.SaveKey(engine, key); got != keyInvalid {
			t.Errorf("%q gave %q", key, got)
		}
	}
	const key = "sk-fake-0123456789"
	if got := c.SaveKey(engine, " "+key+"\n"); got != "" {
		t.Fatalf("refused %q", got)
	}
	if kept, err := c.key(engine).Load(); err != nil || string(kept) != key {
		t.Errorf("kept %q, %v", kept, err)
	}
	state := c.State()
	page, err := json.Marshal(state)
	if err != nil || len(state.Keys) != 2 || !state.Keys[engine] || bytes.Contains(page, []byte(key)) {
		t.Errorf("state %s, %v", page, err)
	}
	if refused := c.Save(state.Settings).Refused; refused != "" {
		t.Fatalf("refused %q", refused)
	}
	if file, err := os.ReadFile(c.path); err == nil && bytes.Contains(file, []byte(key)) {
		t.Error("the key is in the settings")
	}
	if !c.ForgetKey(engine) || c.State().Keys[engine] || !c.ForgetKey(engine) {
		t.Error("the key was not forgotten")
	}
}

func TestYouTubeSecretStaysOnThisSide(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir) // the key of internal/secret, on Linux
	c := &Config{path: filepath.Join(dir, "launcher.json"), data: dir, google: secret.File(filepath.Join(dir, "g"))}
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
	s.Photos = pastedFolders
	if refused := save(path, last, s); refused != "" {
		t.Fatalf("refused %q", refused)
	}
	got, err := config.LoadLauncher(path)
	if err != nil || !slices.Equal(got.Photos.Folders, keptFolders) {
		t.Errorf("%q, %v", got.Photos.Folders, err)
	}
	s.Photos = []string{"Photos"}
	if refused := save(path, last, s); refused != fieldPhotos {
		t.Errorf("refused %q", refused)
	}
}

func TestQBittorrentPasswordStaysOnThisSide(t *testing.T) {
	const password = "fake-password"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := r.Cookie("SID")
		switch {
		case r.URL.Path == "/api/v2/auth/login" && r.PostFormValue("password") == password:
			w.Header().Set("Set-Cookie", "SID=x; HttpOnly; path=/")
			_, _ = w.Write([]byte("Ok."))
		case r.URL.Path == "/api/v2/auth/login":
			_, _ = w.Write([]byte("Fails."))
		case err != nil:
			w.WriteHeader(http.StatusForbidden)
		default:
			_, _ = w.Write([]byte("[]"))
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir) // the key of internal/secret, on Linux
	c := &Config{path: filepath.Join(dir, "launcher.json"), torrents: secret.File(filepath.Join(dir, "q"))}
	if got := c.ConnectQBittorrent(server.URL, "admin", "wrong", false); got != "refused" || c.State().QBittorrent != (QBittorrent{}) {
		t.Errorf("gave %q, kept %+v", got, c.State().QBittorrent)
	}
	if got := c.ConnectQBittorrent("http://a:b@nas", "admin", password, false); got != "invalid" {
		t.Errorf("gave %q", got)
	}
	if got := c.ConnectQBittorrent(server.URL+"/", "admin", password, false); got != "" {
		t.Fatalf("gave %q", got)
	}
	state := c.State()
	page, err := json.Marshal(state)
	if err != nil || state.QBittorrent != (QBittorrent{server.URL, "admin"}) || bytes.Contains(page, []byte(password)) {
		t.Errorf("state %s, %v", page, err)
	}
	before, err := os.ReadFile(c.path)
	if err != nil || bytes.Contains(before, []byte(password)) || bytes.Contains(before, []byte("admin")) {
		t.Errorf("saved %s, %v", before, err)
	}
	// The same address again: the launcher has no reason to start again.
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(c.path, old, old); err != nil {
		t.Fatal(err)
	}
	if got := c.ConnectQBittorrent(server.URL, "admin", "", true); got != "" {
		t.Errorf("the kept password gave %q", got)
	}
	if info, err := os.Stat(c.path); err != nil || !info.ModTime().Equal(old) {
		t.Error("the settings were written for nothing")
	}
	if !c.ForgetQBittorrent() || c.State().QBittorrent != (QBittorrent{}) || !c.ForgetQBittorrent() {
		t.Error("not forgotten")
	}
	if data, err := c.torrents.Load(); err != nil || data != nil {
		t.Error("the password is still there")
	}
	// A broken file is left alone, and nothing is kept.
	if err := os.WriteFile(c.path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := c.ConnectQBittorrent(server.URL, "admin", password, false); got != "failed" {
		t.Errorf("gave %q", got)
	}
	if data, _ := c.torrents.Load(); data != nil {
		t.Error("an account without its address was kept")
	}
}
