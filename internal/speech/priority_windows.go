package speech

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// background starts the process that speaks without a window, and below what the
// user looks at: a video may start meanwhile.
func background(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.BELOW_NORMAL_PRIORITY_CLASS}
}

// lower does nothing more: the priority was chosen at the start.
func lower(int) {}
