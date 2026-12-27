package extras

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// served is a zip with these names, each file holding its name and text, on a server.
func served(t *testing.T, text string, names ...string) (Extra, *http.Client) {
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	for _, name := range names {
		f, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(name + text))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	content := archive.Bytes()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(content) }))
	t.Cleanup(server.Close)
	sum := sha256.Sum256(content)
	return Extra{url: server.URL, size: int64(len(content)), hash: hex.EncodeToString(sum[:])}, server.Client()
}

func TestEngineIsUnpackedAndReplaced(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mpv")
	for _, version := range []string{"1", "2"} {
		e, client := served(t, version, "mpv.com", "mpv.exe", "vulkan-1.dll")
		var done int64
		if err := e.unpack(context.Background(), client, dir, version, func(d, _ int64) { done = d }); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, "mpv.exe")); string(got) != "mpv.exe"+version || done != e.size {
			t.Errorf("mpv.exe = %q, %d received", got, done)
		}
		if !installed(dir, version) || installed(dir, version+".1") {
			t.Errorf("version %s not recognised", version)
		}
	}
	if list, _ := os.ReadDir(dir); len(list) != 3 {
		t.Errorf("only the engine and its version are kept: %v", list)
	}
	if list, _ := os.ReadDir(filepath.Dir(dir)); len(list) != 1 {
		t.Errorf("left beside: %v", list)
	}
	if err := os.Remove(filepath.Join(dir, "vulkan-1.dll")); err != nil || installed(dir, "2") {
		t.Error("an incomplete engine is not installed")
	}
}

func TestEngineRefusesBadZips(t *testing.T) {
	for name, names := range map[string][]string{
		"climbs":    {"mpv.exe", "vulkan-1.dll", "../evil.exe"},
		"absolute":  {"mpv.exe", "vulkan-1.dll", "/evil.exe"},
		"backslash": {"mpv.exe", "vulkan-1.dll", `..\evil.exe`},
		"no dll":    {"mpv.exe"},
		"nested":    {"x/mpv.exe", "x/vulkan-1.dll"},
	} {
		parent := t.TempDir()
		dir := filepath.Join(parent, "mpv")
		e, client := served(t, "", names...)
		if err := e.unpack(context.Background(), client, dir, "1", nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if list, _ := os.ReadDir(parent); len(list) != 0 {
			t.Errorf("%s: left %v", name, list)
		}
	}
}

func TestEngineKeepsTheOldOneOnFailure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "mpv")
	e, client := served(t, "old", "mpv.exe", "vulkan-1.dll")
	if err := e.unpack(context.Background(), client, dir, "1", nil); err != nil {
		t.Fatal(err)
	}
	e, client = served(t, "new", "mpv.exe", "vulkan-1.dll")
	e.hash = "0"
	if e.unpack(context.Background(), client, dir, "2", nil) == nil || !installed(dir, "1") {
		t.Error("another file replaced the engine")
	}
}
