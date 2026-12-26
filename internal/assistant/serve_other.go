//go:build !windows

package assistant

import "os/exec"

func hide(*exec.Cmd) {}
