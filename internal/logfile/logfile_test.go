package logfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "logs", "test.log")
	w, err := Open(path, 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range []string{"aaaa\n", "bbbb\n", "cccc\n", "a record over the limit\n", "dddd\n"} {
		if _, err := w.Write([]byte(record)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		path: "dddd\n", path + ".1": "a record over the limit\n", path + ".2": "cccc\n",
	} {
		if got, err := os.ReadFile(name); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v, want %q", filepath.Base(name), got, err, want)
		}
	}
	if _, err := os.Stat(path + ".3"); err == nil {
		t.Error("too many backups")
	}
}

func TestAppendsAfterReopening(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.log")
	for range 2 {
		w, err := Open(path, 100, 1)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("x"))
		_ = w.Close()
	}
	if got, _ := os.ReadFile(path); string(got) != "xx" {
		t.Errorf("content = %q", got)
	}
}
