package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// The TV and the window of the PC change the same file.
func TestChangesAtTheSameTimeAreAllKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	const count = 24
	var all sync.WaitGroup
	for i := range count {
		all.Go(func() {
			if err := EditLauncher(path, func(l *Launcher) error {
				l.Startup = append(l.Startup, Program{Exe: fmt.Sprintf("%d.exe", i)})
				return nil
			}); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if l, err := LoadLauncher(path); err != nil || len(l.Startup) != count {
		t.Errorf("%d changes were kept, %v", len(l.Startup), err)
	}
	if _, err := os.Stat(path + ".lock"); err == nil {
		t.Error("the lock is still there")
	}
}
