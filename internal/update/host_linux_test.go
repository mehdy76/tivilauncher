package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSendAndReceive(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	stranger, _, _ := ed25519.GenerateKey(nil)
	deb := []byte("!<arch>\ndebian-binary   the rest")
	m, err := Linux.Sign("1.2.0", deb, private)
	if err != nil {
		t.Fatal(err)
	}
	description, _ := json.Marshal(m)
	send := func(description, archive []byte) []byte {
		t.Helper()
		dir := t.TempDir()
		for name, data := range map[string][]byte{Linux.Manifest: description, Linux.Archive: archive} {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var out bytes.Buffer
		if err := Send(&out, dir); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	good := send(description, deb)
	// The answer of the user follows in the same pipe.
	rest := bytes.NewReader(append(bytes.Clone(good), "works\n"...))
	version, archive, err := receive(rest, public, "1.1.0")
	if err != nil || version != "1.2.0" || !bytes.Equal(archive, deb) || rest.Len() != 6 {
		t.Fatalf("%s, %d bytes, %d left, %v", version, len(archive), rest.Len(), err)
	}

	program := []byte("PK")
	forWindows, _ := Windows.Sign("1.2.0", deb, private)
	windows, _ := json.Marshal(forWindows)
	notPackage, _ := Linux.Sign("1.2.0", program, private)
	other, _ := json.Marshal(notPackage)
	for name, test := range map[string]struct {
		data    []byte
		key     ed25519.PublicKey
		current string
	}{
		"same version":       {good, public, "1.2.0"},
		"older":              {good, public, "1.10.0"},
		"development build":  {good, public, "dev"},
		"another key":        {good, stranger, "1.1.0"},
		"no key":             {good, nil, "1.1.0"},
		"another package":    {send(description, append(bytes.Clone(deb), 'x')), public, "1.1.0"},
		"signed for Windows": {send(windows, deb), public, "1.1.0"},
		"not a package":      {send(other, program), public, "1.1.0"},
		"cut":                {good[:len(good)-1], public, "1.1.0"},
		"nothing":            {nil, public, "1.1.0"},
		"huge":               {[]byte{0xFF, 0xFF, 0xFF, 0xFF}, public, "1.1.0"},
	} {
		if _, _, err := receive(bytes.NewReader(test.data), test.key, test.current); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestResultFile(t *testing.T) {
	if got := resultFile("/usr/lib/tivilauncher/"); got != "/var/lib/tivilauncher/update.json" {
		t.Error(got)
	}
	dir := t.TempDir()
	if err := (Result{Version: "1.2.0"}).Write(dir); err != nil {
		t.Fatal(err)
	}
	// Root writes it, for the account of the TV.
	if info, err := os.Stat(filepath.Join(dir, resultName)); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("%v, %v", info.Mode(), err)
	}
}

func TestAwaitResult(t *testing.T) {
	dir := t.TempDir()
	ended := make(chan error, 1)
	ended <- errors.New("refused")
	if err := awaitResult(context.Background(), dir, time.Time{}, "1.2.0", ended); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("%v", err)
	}
	if err := (Result{Version: "1.2.0"}).Write(dir); err != nil {
		t.Fatal(err)
	}
	if err := awaitResult(context.Background(), dir, time.Time{}, "1.2.0", nil); err != nil {
		t.Error(err)
	}
	if err := (Result{Version: "1.2.0", Error: "back"}).Write(dir); err != nil {
		t.Fatal(err)
	}
	if err := awaitResult(context.Background(), dir, time.Time{}, "1.2.0", nil); err == nil || err.Error() != "back" {
		t.Errorf("%v", err)
	}
}
