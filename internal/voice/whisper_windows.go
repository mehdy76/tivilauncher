package voice

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const (
	cliName    = "whisper-cli.exe"
	serverName = "whisper-server.exe"

	statusDLLNotFound = 0xC0000135
)

// needed are the files without which there is no recognition.
var needed = []string{cliName, "whisper.dll", "ggml.dll", "ggml-base.dll"}

// prepare starts a program of whisper without a window.
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

func run(cmd *exec.Cmd) error { return cmd.Run() }

// missingLibrary says what a program that did not start lacks, if that is why.
func missingLibrary(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && uint32(exit.ExitCode()) == statusDLLNotFound {
		return errors.New("the Visual C++ runtime is missing")
	}
	return nil
}
