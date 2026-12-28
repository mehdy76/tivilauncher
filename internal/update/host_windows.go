package update

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	installTimeout = 2 * time.Minute
	createNoWindow = 0x08000000 // or a console would flash on the TV
)

// native is what this system downloads.
var native = Windows

func resultFile(dir string) string { return filepath.Join(dir, resultName) }

// share is for Linux: here a file gets the access of its folder.
func share(string) error { return nil }

// Install starts the elevated task and waits for the programs to be in place.
// dir is where they are.
func Install(ctx context.Context, dir, version string) error {
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	started := modified(dir)
	command := exec.CommandContext(ctx, filepath.Join(system, "schtasks.exe"), "/Run", "/TN", TaskName)
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if err := command.Run(); err != nil {
		return fmt.Errorf("start the %s task: %w (is this version installed?)", TaskName, err)
	}
	return awaitResult(ctx, dir, started, version, nil)
}

var (
	procGetLastInputInfo        = windows.NewLazySystemDLL("user32.dll").NewProc("GetLastInputInfo")
	procGetTickCount            = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount")
	procSetThreadExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")
)

// SinceInput returns how long ago a key was pressed, on the remote included.
func SinceInput() time.Duration {
	info := struct{ size, time uint32 }{size: 8}
	if ok, _, _ := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&info))); ok == 0 {
		return 0
	}
	now, _, _ := procGetTickCount.Call()
	return time.Duration(uint32(now)-info.time) * time.Millisecond // right even after a wraparound
}

// KeepAwake starts the delay before sleep over, once.
func KeepAwake() {
	const systemRequired = 1
	_, _, _ = procSetThreadExecutionState.Call(systemRequired)
}
