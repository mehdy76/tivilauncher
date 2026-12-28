package secret

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// isolate keeps the key of the tests apart from that of the user.
func isolate(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	id := filepath.Join(t.TempDir(), "machine-id")
	if err := os.WriteFile(id, []byte("0123456789abcdef\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := machineID
	machineID = id
	t.Cleanup(func() { machineID = before })
}

func TestKey(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	// Several programs may save their first secret together.
	var group sync.WaitGroup
	files := make([]File, 8)
	for i := range files {
		files[i] = File(filepath.Join(dir, string(rune('a'+i))))
		group.Go(func() {
			if err := files[i].Save([]byte("x")); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	for _, f := range files {
		if data, err := f.Load(); string(data) != "x" || err != nil {
			t.Errorf("%s: %q, %v", f, data, err)
		}
		if info, err := os.Stat(string(f)); err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v, %v", f, info.Mode(), err)
		}
	}
	key := filepath.Join(os.Getenv("XDG_DATA_HOME"), "TiviLauncher", keyName)
	if info, err := os.Stat(key); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key: %v, %v", info, err)
	}
	if names, _ := os.ReadDir(filepath.Dir(key)); len(names) != 1 {
		t.Errorf("left %d files", len(names))
	}
	// Another PC.
	if err := os.WriteFile(machineID, []byte("another\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files[0].Load(); err == nil {
		t.Error("read on another machine")
	}
	// Without its key, a secret is an error, and no new key is made.
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	if _, err := files[0].Load(); err == nil {
		t.Error("read without a key")
	}
	if _, err := os.Stat(key); err == nil {
		t.Error("reading made a key")
	}
}
