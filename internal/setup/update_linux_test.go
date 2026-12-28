package setup

import (
	"os"
	"path/filepath"
	"testing"
)

// The rest needs root and dpkg: packaging/linux/test-package.sh tries it.

func TestControl(t *testing.T) {
	const status = `Package: tivilauncher
Status: install ok installed
Priority: optional
Version: 1.2.0
Conffiles:
 /etc/x 0123
 /etc/y 4567
Description: a launcher
 for the TV
 .
 with a remote
`
	const want = `Package: tivilauncher
Priority: optional
Version: 1.2.0
Description: a launcher
 for the TV
 .
 with a remote
`
	if got := control(status); got != want {
		t.Errorf("got\n%s", got)
	}
}

func TestCopyInto(t *testing.T) {
	from, tree := t.TempDir(), t.TempDir()
	program, link := filepath.Join(from, "a"), filepath.Join(from, "b")
	if err := os.WriteFile(program, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a", link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{from, program, link, filepath.Join(from, "gone")} {
		if err := copyInto(tree, path, path); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(filepath.Join(tree, program)); err != nil || info.Mode().Perm() != 0o755 {
		t.Errorf("%v", err)
	}
	if target, err := os.Readlink(filepath.Join(tree, link)); err != nil || target != "a" {
		t.Errorf("%s, %v", target, err)
	}
}

func TestOnlyRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("this is root")
	}
	if Update(filepath.Join(t.TempDir(), "x"), "1.2.0", nil, nil) == nil || Recover(t.TempDir()) == nil {
		t.Error("an account installs packages")
	}
}
