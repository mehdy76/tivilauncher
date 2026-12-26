package setup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tivilauncher/internal/update"
)

func TestSwap(t *testing.T) {
	broken := errors.New("broken")
	nothing := func() error { return nil }
	fails := func() error { return broken }
	failsOnce := func() func() error {
		calls := 0
		return func() error {
			if calls++; calls == 1 {
				return broken
			}
			return nil
		}
	}
	tests := map[string]struct {
		pause, resume, works func() error
		updated              bool
	}{
		"works":                       {nothing, nothing, nothing, true},
		"launcher broken":             {nothing, nothing, fails, false},
		"bridge broken":               {nothing, failsOnce(), nothing, false},
		"bridge cannot be stopped":    {failsOnce(), nothing, nothing, false},
		"bridge can never be stopped": {fails, nothing, nothing, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a.exe")
			if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			err := swap(dir, "1.1.0", map[string][]byte{"a.exe": []byte("new"), "b.exe": []byte("new")}, test.pause, test.resume, test.works)
			if (err == nil) != test.updated || (err != nil && !errors.Is(err, broken)) {
				t.Errorf("err = %v", err)
			}
			want := "old"
			if test.updated {
				want = "new"
			}
			if data, _ := os.ReadFile(path); string(data) != want {
				t.Errorf("program = %s, want %s", data, want)
			}
			if _, err := os.Stat(filepath.Join(dir, "b.exe")); (err == nil) != test.updated {
				t.Errorf("added program: %v", err)
			}
			// Kept only if going back failed as well.
			if stuck := name == "bridge can never be stopped"; Interrupted(dir) != stuck {
				t.Errorf("backup left: %v", !stuck)
			}
		})
	}
}

func TestRecover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.exe")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"a.exe": []byte("new")}
	nothing := func() error { return nil }
	powerCut := func() error { panic("power cut") }
	func() {
		defer func() { _ = recover() }()
		_ = swap(dir, "1.1.0", files, nothing, nothing, powerCut)
	}()
	if data, _ := os.ReadFile(path); string(data) != "new" || !Interrupted(dir) {
		t.Fatalf("not interrupted: %s", data)
	}
	if err := swap(dir, "1.2.0", files, nothing, nothing, nothing); err == nil {
		t.Error("the only backup could have been lost")
	}
	if err := Recover(dir); err != nil {
		t.Fatal(err)
	}
	result := update.ReadResult(dir)
	if data, _ := os.ReadFile(path); string(data) != "old" || Interrupted(dir) || result.Version != "1.1.0" || result.Error == "" {
		t.Errorf("program %s, result %+v", data, result)
	}
}
