package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	installTimeout = 2 * time.Minute
	resultInterval = 300 * time.Millisecond
	createNoWindow = 0x08000000 // or a console would flash on the TV
)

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
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("installation: %w", ctx.Err())
		case <-time.After(resultInterval):
		}
		if modified(dir).Equal(started) {
			continue
		}
		result := ReadResult(dir)
		if result.Error != "" {
			return errors.New(result.Error)
		}
		if result.Version == version {
			return nil
		}
	}
}

func modified(dir string) time.Time {
	info, err := os.Stat(filepath.Join(dir, resultName))
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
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
