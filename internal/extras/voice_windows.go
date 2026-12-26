package extras

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"tivilauncher/tools"
)

// voiceRuntime are the libraries of VoiceRuntime that whisper.cpp needs.
var voiceRuntime = []string{"msvcp140.dll", "vcruntime140.dll", "vcruntime140_1.dll", "vcomp140.dll"}

// VoiceRuntimeMissing reports whether VoiceRuntime has to be installed.
func VoiceRuntimeMissing() bool {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return true
	}
	for _, name := range voiceRuntime {
		if _, err := os.Stat(filepath.Join(system, name)); err != nil {
			return true
		}
	}
	return false
}

// InstallVoice installs the speech recognition into to, for the current account,
// with the script that also does it by hand.
func InstallVoice(ctx context.Context, to string) (err error) {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "voice-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	script := filepath.Join(dir, "install-voice.ps1")
	if err := os.WriteFile(script, tools.InstallVoice, 0o600); err != nil {
		return err
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, filepath.Join(system, `WindowsPowerShell\v1.0\powershell.exe`),
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-To", to)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("install the voice: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
