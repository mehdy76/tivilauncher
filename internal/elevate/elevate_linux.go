// Package elevate runs a program as administrator, after polkit has asked.
package elevate

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrRefused means that the user, or a policy, said no.
var ErrRefused = errors.New("administrator rights refused")

// Exit codes of pkexec itself.
const (
	dismissed     = 126 // the user closed the question
	notAuthorized = 127
)

var pkexec = "/usr/bin/pkexec"

// Run runs exe and waits for its exit code. The question is asked by the polkit
// agent of the session, which places its own window: window is not used.
//
// pkexec gives 126 and 127 for its own failures, so the program that runs must
// not use them.
func Run(_ uintptr, exe string, args ...string) (exitCode uint32, err error) {
	// pkexec looks for it from the folder of the administrator.
	exe, err = filepath.Abs(exe)
	if err != nil {
		return 0, err
	}
	if _, err := os.Stat(exe); err != nil {
		return 0, fmt.Errorf("run %s as administrator: %w", exe, err)
	}
	var said strings.Builder
	// Without its own agent, which would ask on a terminal that nobody sees.
	cmd := exec.Command(pkexec, append([]string{"--disable-internal-agent", exe}, args...)...)
	cmd.Stderr = &said
	err = cmd.Run()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		if err != nil {
			return 0, fmt.Errorf("run %s as administrator: %w", exe, err)
		}
		return 0, nil
	}
	switch code := exit.ExitCode(); {
	case code == dismissed:
		return 0, ErrRefused
	case code == notAuthorized:
		return 0, fmt.Errorf("%w: %s", ErrRefused, strings.TrimSpace(said.String()))
	case code < 0:
		return 0, fmt.Errorf("run %s as administrator: %w", exe, err)
	default:
		return uint32(code), nil
	}
}
