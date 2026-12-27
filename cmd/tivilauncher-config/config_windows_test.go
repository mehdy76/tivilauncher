package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tivilauncher/internal/preferences"
	"tivilauncher/internal/secret"
)

func TestKeyStaysOnThisSide(t *testing.T) {
	for _, engine := range preferences.Keyed {
		t.Run(engine, func(t *testing.T) { testKey(t, engine) })
	}
	if c := (&Config{secrets: preferences.Secrets(t.TempDir())}); c.SaveKey("../x", "sk-fake-0123456789") != preferences.SecretInvalid || c.ForgetKey("../x") {
		t.Error("a key for an unknown engine")
	}
}

func testKey(t *testing.T, engine string) {
	dir := t.TempDir()
	c := &Config{path: filepath.Join(dir, "launcher.json"), secrets: preferences.Secrets(dir)}
	for _, key := range []string{"", "short", "two words here", "cl\u00e9-secr\u00e8te"} {
		if got := c.SaveKey(engine, key); got != preferences.SecretInvalid {
			t.Errorf("%q gave %q", key, got)
		}
	}
	const key = "sk-fake-0123456789"
	if got := c.SaveKey(engine, " "+key+"\n"); got != "" {
		t.Fatalf("refused %q", got)
	}
	if kept, err := c.secrets.Key(engine).Load(); err != nil || string(kept) != key {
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
	c := &Config{path: filepath.Join(dir, "launcher.json"), secrets: preferences.Secrets(dir)}
	const id, code = "123-abc.apps.googleusercontent.com", "GOCSPX-fake"
	for _, wrong := range [][2]string{{"", ""}, {id, ""}, {"123-abc", code}, {id, "two words"}} {
		if got := c.SaveYouTube(wrong[0], wrong[1]); got != preferences.SecretInvalid {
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
