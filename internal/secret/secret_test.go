package secret

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestFile(t *testing.T) {
	isolate(t)
	f := File(filepath.Join(t.TempDir(), "sub", "token"))
	if data, err := f.Load(); data != nil || err != nil {
		t.Fatalf("no file: %q, %v", data, err)
	}
	for _, secret := range []string{"first", "second one"} {
		if err := f.Save([]byte(secret)); err != nil {
			t.Fatal(err)
		}
		if data, err := f.Load(); string(data) != secret || err != nil {
			t.Fatalf("loaded %q, %v", data, err)
		}
		if raw, _ := os.ReadFile(string(f)); bytes.Contains(raw, []byte(secret)) {
			t.Error("stored in clear")
		}
	}
	if err := os.WriteFile(string(f), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(); err == nil {
		t.Error("garbage was accepted")
	}
	for range 2 {
		if err := f.Delete(); err != nil {
			t.Error(err)
		}
	}
}
