package mpv

import (
	"path/filepath"
	"testing"
)

func TestStartFailure(t *testing.T) {
	if _, err := Start(filepath.Join(t.TempDir(), "mpv.exe"), 0, nil); err == nil {
		t.Error("no program, no error")
	}
	if _, err := Start(`C:\Windows\System32\whoami.exe`, 0, nil); err == nil {
		t.Error("another program, no error")
	}
}
