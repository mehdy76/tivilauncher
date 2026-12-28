package elevate

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A script stands for pkexec: it ends with the code that the program asks for,
// and keeps what it was given.
func TestRun(t *testing.T) {
	dir := t.TempDir()
	fake, seen := filepath.Join(dir, "pkexec"), filepath.Join(dir, "seen")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + seen + "'\nexit \"$3\"\n"
	if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	real := pkexec
	pkexec = fake
	defer func() { pkexec = real }()

	for code, want := range map[string]uint32{"0": 0, "3": 3} {
		if got, err := Run(0, fake, code, "a b;c"); got != want || err != nil {
			t.Errorf("%s: %d, %v", code, got, err)
		}
		given, _ := os.ReadFile(seen)
		if want := "--disable-internal-agent\n" + fake + "\n" + code + "\na b;c\n"; string(given) != want {
			t.Errorf("given %q", given)
		}
	}
	for _, code := range []string{"126", "127"} {
		if _, err := Run(0, fake, code); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v", code, err)
		}
	}
	if _, err := Run(0, filepath.Join(dir, "missing")); err == nil || errors.Is(err, ErrRefused) {
		t.Errorf("missing program: %v", err)
	}
}
