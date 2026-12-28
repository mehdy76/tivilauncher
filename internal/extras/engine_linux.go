package extras

import (
	"context"
	"fmt"
	"os/exec"
)

// EngineVersion is empty: mpv is that of the system, which updates it.
const EngineVersion = ""

// Engine is mpv, from the package of the distribution: nothing is downloaded.
var Engine = Extra{Name: "mpv"}

// EnginePath is the program that reads the videos, wherever dir is.
func EnginePath(string) string {
	if path, err := exec.LookPath("mpv"); err == nil {
		return path
	}
	return "mpv"
}

// EngineInstalled reports whether the system has mpv.
func EngineInstalled(string) bool {
	_, err := exec.LookPath("mpv")
	return err == nil
}

// InstallEngine cannot install a package: that takes the rights of the
// administrator. It looks again, for the "try again" of the TV to succeed once
// somebody has installed it.
func InstallEngine(_ context.Context, dir string, _ func(done, total int64)) error {
	if !EngineInstalled(dir) {
		return fmt.Errorf("install the mpv package: %w", ErrUnavailable)
	}
	return nil
}
