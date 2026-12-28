package main

import (
	"errors"
	"log/slog"
	"os/exec"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"tivilauncher/internal/config"
)

const usage = `Usage, from the TV account and without elevation:
  tivilauncher-shell install    start this account on TiviLauncher instead of the desktop
  tivilauncher-shell uninstall  give this account its desktop back
  tivilauncher-shell status     show what this account starts on
  tivilauncher-shell run        what Windows starts: the launcher, supervised
`

// dispatchSystem has no other command here.
func dispatchSystem([]string) (done bool, err error) { return false, nil }

// family is what ends along with this program.
type family struct{ job windows.Handle }

// newFamily ends the launcher along with this program: restarted, it could not start
// a second one.
func newFamily(*slog.Logger, string) (*family, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return &family{}, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	return &family{job}, err
}

func (f *family) launch(path string) (int, error) {
	cmd := exec.Command(path)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	if f.job != 0 {
		_ = cmd.Process.WithHandle(func(process uintptr) {
			_ = windows.AssignProcessToJobObject(f.job, windows.Handle(process))
		})
	}
	err := cmd.Wait()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// end is for Linux: here the desktop takes over, with the programs that run.
func (*family) end() {}

func (*family) startProgram(program config.Program) error {
	path, err := registry.ExpandString(program.Exe)
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(filepath.Clean(path))
	if err != nil {
		return err
	}
	args, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(program.Args))
	if err != nil {
		return err
	}
	// Minimised, so that it does not cover the home screen.
	return windows.ShellExecute(0, nil, file, args, nil, windows.SW_SHOWMINNOACTIVE)
}
