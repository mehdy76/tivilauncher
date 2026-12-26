package apps

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/config"
)

var consoleApp = config.App{ID: "ping", Exe: `%SystemRoot%\System32\cmd.exe`, Args: []string{"/c", "ping -n 30 127.0.0.1 >nul"}}

func TestExePathExpandsVariables(t *testing.T) {
	want := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	if got := exePath(consoleApp); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	sys := newSystem()
	if !sys.installed(consoleApp) || sys.installed(config.App{Exe: `C:\nope\nope.exe`}) || sys.installed(config.App{Exe: `C:\Windows`}) {
		t.Error("installed is wrong")
	}
}

// Real processes: killing the job must also end the child started by cmd.
func TestJobEndsWholeTree(t *testing.T) {
	p, err := newSystem().start(consoleApp)
	if err != nil {
		t.Fatal(err)
	}
	job := p.(*jobProcess)
	time.Sleep(500 * time.Millisecond)
	if p.exited() || !job.active() {
		t.Fatal("not running")
	}

	if err := windows.TerminateJobObject(job.job, 1); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if !job.exited() || job.active() {
		t.Error("something survived")
	}
	job.close()
}

func TestStartFailure(t *testing.T) {
	if _, err := newSystem().start(config.App{Exe: `C:\nope\nope.exe`}); err == nil {
		t.Error("no error for a missing program")
	}
}
