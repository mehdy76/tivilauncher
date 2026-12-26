package extras

import (
	"context"
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// run waits for the installer. One that wants Windows restarted has succeeded.
func run(ctx context.Context, path string, args []string) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && syscall.Errno(exit.ExitCode()) == windows.ERROR_SUCCESS_REBOOT_REQUIRED {
		return nil
	}
	return err
}
