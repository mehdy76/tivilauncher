package remotefilter

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func archive(t *testing.T, names ...string) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for _, name := range names {
		file, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, name); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestUnpack(t *testing.T) {
	var names []string
	for _, name := range contents {
		names = append(names, strings.ReplaceAll(name, "/", `\`)) // as in the release
	}
	files, err := unpack(archive(t, append(names, `..\elsewhere.ps1`, `tools\listen.ps1`)...))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(contents) {
		t.Errorf("files = %d, want only the %d needed", len(files), len(contents))
	}
	dir := t.TempDir()
	if err := write(dir, files); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "package", name+".inf")); err != nil {
		t.Error(err)
	}
	if _, err := unpack(archive(t, names[1:]...)); err == nil {
		t.Error("incomplete archive accepted")
	}
	if _, err := unpack([]byte("not an archive")); err == nil {
		t.Error("anything accepted")
	}
}

func TestInfVersion(t *testing.T) {
	const inf = "[Version]\r\nCatalogFile = xiaomi-remote-filter.cat\r\nDriverVer   = 12/26/2026,1.0.0.0\r\n"
	if got := infVersion([]byte(inf)); got != "1.0.0.0" {
		t.Errorf("version = %q", got)
	}
	if got := infVersion([]byte(strings.Replace(inf, name, "other", 1))); got != "" {
		t.Errorf("another driver taken for the filter: %q", got)
	}
}

func TestIsRemote(t *testing.T) {
	for id, want := range map[string]bool{
		`BTHLEDevice\{00001812-0000-1000-8000-00805f9b34fb}_Dev_VID&012717_PID&32b2_REV&1027_000000000000\9&1&3&0021`: true,
		`BTHLEDEVICE\{0000180F-0000-1000-8000-00805F9B34FB}_DEV_VID&012717_PID&32B2_REV&1027_000000000000\9&1&3&001D`: false, // the battery
		`BTHLEDEVICE\{00001812-0000-1000-8000-00805F9B34FB}_DEV_VID&02046D_PID&B342_REV&0001_000000000000\9&1&3&0021`: false,
	} {
		if got := isRemote(id); got != want {
			t.Errorf("%s: %v", id, got)
		}
	}
}

// Asks Windows, whatever is paired with this PC.
func TestDetect(t *testing.T) {
	state, err := Detect()
	if err != nil {
		t.Fatal(err)
	}
	if state.Active() && (!state.Paired || Installed() == "") {
		t.Errorf("state = %+v, package %q", state, Installed())
	}
	t.Logf("paired %v, filter %q, package %q", state.Paired, state.Version, Installed())
}

func TestUninstallLeavesAnothersDriver(t *testing.T) {
	// Without the directory that Install creates, no script runs.
	if err := Uninstall(t.TempDir(), io.Discard); err != nil {
		t.Error(err)
	}
}

func TestRunScript(t *testing.T) {
	for code, works := range map[string]bool{"Write-Output fine": true, "throw 'no'": false} {
		path := filepath.Join(t.TempDir(), "a.ps1")
		// The provider that install.ps1 needs comes from a module of Windows.
		if err := os.WriteFile(path, []byte("Get-ChildItem Cert:\\LocalMachine\\Root | Out-Null\n"+code), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := runScript(path, &out); (err == nil) != works {
			t.Errorf("%s: %v: %s", code, err, out.String())
		}
	}
}

func TestOlder(t *testing.T) {
	for version, want := range map[string]bool{"1.2.0.0": false, "1.1.9.0": true, "1.10.0.0": false, "0.9.0.0": true} {
		if got := Older(version, "1.2.0"); got != want {
			t.Errorf("%s: %v", version, got)
		}
	}
}
