package speech

import (
	"os/exec"
	"syscall"
)

// niceness keeps the voice below what the user looks at: a video may start meanwhile.
const niceness = 10

// background has nothing to set before the start here.
func background(*exec.Cmd) {}

// lower gives way to the rest; the threads made afterwards inherit it. Without it,
// the voice is still said.
func lower(pid int) { _ = syscall.Setpriority(syscall.PRIO_PROCESS, pid, niceness) }
