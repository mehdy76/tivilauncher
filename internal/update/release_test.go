package update

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, test := range []struct {
		a, b string
		want bool
	}{
		{"1.2.0", "1.1.9", true}, {"1.10.0", "1.9.0", true}, {"2.0.0", "1.9.9", true},
		{"1.2.0", "1.2.0", false}, {"1.1.0", "1.2.0", false},
		{"1.2", "1.1.0", false}, {"v1.2.0", "1.1.0", false}, {"1.2.0-rc1", "1.1.0", false},
		{"01.2.0", "1.1.0", false}, {"1.2.0", "dev", false}, {"-1.0.0", "0.0.0", false},
	} {
		if got := Newer(test.a, test.b); got != test.want {
			t.Errorf("Newer(%s, %s) = %v", test.a, test.b, got)
		}
	}
}

func release(t *testing.T, key ed25519.PrivateKey, version string, files map[string][]byte) (description, archive []byte) {
	t.Helper()
	archive, err := Pack(files)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Windows.Sign(version, archive, key)
	if err != nil {
		t.Fatal(err)
	}
	if description, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	return description, archive
}

func TestLoad(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	_, stranger, _ := ed25519.GenerateKey(nil)
	good := map[string][]byte{"tivilauncher.exe": []byte("new")}
	description, archive := release(t, private, "1.2.0", good)
	forged, _ := release(t, stranger, "1.2.0", good)
	old, _ := release(t, private, "1.0.0", good)
	escaping, escapingArchive := release(t, private, "1.2.0", map[string][]byte{`..\tivilauncher.exe`: nil})
	var renamed Manifest
	_ = json.Unmarshal(old, &renamed)
	renamed.Version = "9.0.0"
	relabelled, _ := json.Marshal(renamed)

	tests := map[string]struct {
		description, archive []byte
		key                  ed25519.PublicKey
		ok                   bool
	}{
		"good":                 {description, archive, public, true},
		"signed by a stranger": {forged, archive, public, false},
		"old release":          {old, archive, public, false},
		"old release renamed":  {relabelled, archive, public, false},
		"other archive":        {description, append([]byte("x"), archive...), public, false},
		"path in the archive":  {escaping, escapingArchive, public, false},
		"no key":               {description, archive, nil, false},
		"not JSON":             {[]byte("<html>"), archive, public, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			for file, data := range map[string][]byte{Windows.Manifest: test.description, Windows.Archive: test.archive} {
				if err := os.WriteFile(filepath.Join(dir, file), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			version, files, err := load(dir, test.key, "1.1.0")
			if (err == nil) != test.ok {
				t.Fatalf("err = %v", err)
			}
			if test.ok && (version != "1.2.0" || string(files["tivilauncher.exe"]) != "new") {
				t.Errorf("version %s, files %v", version, files)
			}
			if !test.ok && files != nil {
				t.Error("files returned along with an error")
			}
		})
	}
}

func TestClient(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	description, archive := release(t, private, "1.2.0", map[string][]byte{"tivilauncher.exe": []byte("new")})
	downloads := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/latest/download/"+Windows.Manifest, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(description) })
	mux.HandleFunc("/download/v1.2.0/"+Windows.Archive, func(w http.ResponseWriter, _ *http.Request) {
		downloads++
		_, _ = w.Write(archive)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	c := newClient(t.TempDir())
	c.base, c.key, c.Format = server.URL, public, Windows

	for range 2 { // the second time, nothing to download
		m, data, err := c.latest(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := c.fetch(context.Background(), m, data); err != nil {
			t.Fatal(err)
		}
	}
	if _, files, err := load(c.dir, public, "1.0.0"); err != nil || len(files) != 1 || downloads != 1 {
		t.Errorf("files %d, downloads %d, %v", len(files), downloads, err)
	}
	c.base += "/nowhere"
	if _, _, err := c.latest(context.Background()); !errors.Is(err, errNoRelease) {
		t.Errorf("no release: %v", err)
	}
}

// The programs already installed only know these names and this message.
func TestWindowsFormatNeverChanges(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	description, archive := release(t, private, "1.2.0", map[string][]byte{"tivilauncher.exe": []byte("new")})
	var m struct {
		Version   string
		SHA256    string
		Signature []byte
	}
	if err := json.Unmarshal(description, &m); err != nil {
		t.Fatal(err)
	}
	if Windows.Manifest != "tivilauncher.json" || Windows.published("1.2.0") != "tivilauncher.zip" ||
		!ed25519.Verify(public, []byte("tivilauncher release\n1.2.0\n"+m.SHA256+"\n"), m.Signature) {
		t.Error("the versions already installed would refuse it")
	}
	// Neither system takes the file of the other.
	if _, err := Linux.parse(description, public); err == nil {
		t.Error("Linux took a release for Windows")
	}
	other, err := Linux.Sign("1.2.0", archive, private)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(other)
	if _, err := Windows.parse(data, public); err == nil {
		t.Error("Windows took a release for Linux")
	}
	if _, err := Linux.parse(data, public); err != nil || Linux.published("1.2.0") != "tivilauncher_1.2.0_amd64.deb" {
		t.Error("Linux refused its own release", err)
	}
}
