package webview

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOptions(t *testing.T) {
	list := options("/data/p", "class", Options{Language: "fr", Muted: true, Arguments: `--a="x y, z" --host-resolver-rules="MAP localhost ~NOTFOUND"`})
	for _, want := range []string{"--remote-debugging-pipe", "--user-data-dir=/data/p", "--a=x y, z", "--host-resolver-rules=MAP localhost ~NOTFOUND", "--lang=fr", "--mute-audio", "--disable-extensions", densityOption + "1"} {
		if !slices.Contains(list, want) {
			t.Errorf("without %s", want)
		}
	}
	for _, option := range list {
		if strings.Contains(option, "sandbox") || strings.HasPrefix(option, "--remote-debugging-port") {
			t.Errorf("with %s", option)
		}
	}
	if list := options("p", "c", Options{Extensions: true, Arguments: densityOption + "1.5"}); slices.Contains(list, "--disable-extensions") || slices.Contains(list, densityOption+"1") {
		t.Errorf("with extensions: %v", list)
	}
}

func TestFindProgram(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"snap", "chrome"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "snap"), filepath.Join(dir, "chromium")); err != nil {
		t.Fatal(err)
	}
	look := func(have ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			if slices.Contains(have, name) {
				return filepath.Join(dir, map[string]string{"chromium": "chromium"}[name]+map[bool]string{true: "chrome"}[name != "chromium"]), nil
			}
			return "", exec.ErrNotFound
		}
	}
	if path, snap, err := findProgram(look("chromium", "google-chrome")); err != nil || snap || filepath.Base(path) != "chrome" {
		t.Errorf("chrome first: %s, %v, %v", path, snap, err)
	}
	if _, snap, err := findProgram(look("chromium")); err != nil || !snap {
		t.Errorf("a snap: %v, %v", snap, err)
	}
	if _, _, err := findProgram(look()); !errors.Is(err, errNoBrowser) {
		t.Errorf("none: %v", err)
	}
	t.Setenv("HOME", "/home/tv")
	if folder, _ := profileFolder("/home/tv/.local/share/TiviLauncher/webview-browser", true); folder != "/home/tv/snap/chromium/common/tivilauncher/webview-browser" {
		t.Errorf("folder of a snap: %s", folder)
	}
}

func TestFree(t *testing.T) {
	profile := t.TempDir()
	lock := filepath.Join(profile, "SingletonLock")
	if err := free(profile); err != nil {
		t.Errorf("no lock: %v", err)
	}
	browser := exec.Command("sh", "-c", "sleep 60; : --user-data-dir=x")
	if err := browser.Start(); err != nil {
		t.Fatal(err)
	}
	for range 100 { // until it is the shell, and no more a copy of this program
		if command, _ := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", browser.Process.Pid)); strings.HasPrefix(string(command), "sh\x00") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.Symlink(fmt.Sprintf("my-tv-%d", browser.Process.Pid), lock); err != nil {
		t.Fatal(err)
	}
	if err := free(profile); !Busy(err) {
		t.Errorf("in use: %v", err)
	}
	_ = browser.Process.Kill()
	_ = browser.Wait()
	if err := free(profile); err != nil {
		t.Errorf("left behind: %v", err)
	}
	if _, err := os.Lstat(lock); err == nil {
		t.Error("the lock stays")
	}
}

func TestSettle(t *testing.T) {
	profile := t.TempDir()
	path := filepath.Join(profile, "Default", "Preferences")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"profile":{"name":"TV","exit_type":"Crashed"},"kept":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := settle(profile, Options{Language: "fr"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Kept    int
		Profile struct {
			Name     string
			ExitType string         `json:"exit_type"`
			Contents map[string]int `json:"default_content_setting_values"`
		}
		Intl struct {
			Languages string `json:"accept_languages"`
		}
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Kept != 1 || got.Profile.Name != "TV" || got.Profile.ExitType != "Normal" || got.Profile.Contents["geolocation"] != 2 || got.Intl.Languages != "fr-FR,fr,en-US,en" {
		t.Errorf("settings: %+v", got)
	}
}
