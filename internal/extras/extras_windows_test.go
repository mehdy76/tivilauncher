package extras

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/config"
)

func TestDownloadChecksTheFile(t *testing.T) {
	const content = "an installer"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/there" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(content))
	}))
	defer server.Close()
	sum := sha256.Sum256([]byte(content))
	good := Extra{url: server.URL + "/there", size: int64(len(content)), hash: hex.EncodeToString(sum[:])}
	other, longer, missing := good, good, good
	other.hash = strings.Repeat("0", 64)
	longer.size--
	missing.url = server.URL + "/gone"
	for name, test := range map[string]struct {
		extra Extra
		works bool
	}{"good": {good, true}, "other content": {other, false}, "longer": {longer, false}, "missing": {missing, false}} {
		path := filepath.Join(t.TempDir(), "a.exe")
		err := test.extra.download(context.Background(), server.Client(), path, nil)
		if (err == nil) != test.works {
			t.Errorf("%s: err = %v", name, err)
		}
		if got, _ := os.ReadFile(path); test.works && string(got) != content {
			t.Errorf("%s: content = %q", name, got)
		}
	}
}

func TestRedirectsStayEncrypted(t *testing.T) {
	server := httptest.NewServer(http.RedirectHandler("http://127.0.0.1:1/", http.StatusFound))
	defer server.Close()
	err := Extra{url: server.URL}.download(context.Background(), newHTTPClient(), filepath.Join(t.TempDir(), "a.exe"), nil)
	if err == nil || !strings.Contains(err.Error(), "redirect refused") {
		t.Errorf("err = %v", err)
	}
}

func TestFailedInstallLeavesNothing(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	parent := t.TempDir()
	if err := (Extra{url: server.URL}).Install(context.Background(), parent, nil); err == nil {
		t.Error("no error")
	}
	if left, _ := os.ReadDir(parent); len(left) > 0 {
		t.Errorf("left: %v", left)
	}
}

func TestRunExitCodes(t *testing.T) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	for code, works := range map[string]bool{"0": true, "3010": true, "1602": false} {
		err := run(context.Background(), filepath.Join(system, "cmd.exe"), []string{"/c", "exit", code})
		if (err == nil) != works {
			t.Errorf("exit code %s: err = %v", code, err)
		}
	}
}

// The setup finds out with the default settings whether they are installed.
func TestExtrasAreDefaultApplications(t *testing.T) {
	for _, e := range []Extra{VacuumTube, Jellyfin} {
		if !slices.ContainsFunc(config.DefaultLauncher().Apps, func(a config.App) bool { return a.ID == e.ID && a.Exe != "" }) {
			t.Errorf("%s: no application %q", e.Name, e.ID)
		}
	}
}

func TestCheckRefusesAnotherFile(t *testing.T) {
	content := []byte("a driver")
	sum := sha256.Sum256(content)
	e := Extra{hash: hex.EncodeToString(sum[:])}
	if err := e.Check(content); err != nil {
		t.Error(err)
	}
	if e.Check([]byte("another driver")) == nil || e.Check(nil) == nil {
		t.Error("another file accepted")
	}
}
