package remotefilter

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	// keptName is a directory next to the programs, with what removes the driver.
	// It exists only if the setup installed the driver: another program may use one
	// that was installed by hand.
	keptName = "remote-filter"

	installScript   = "install.ps1"
	uninstallScript = "uninstall.ps1"
	license         = "LICENSE"

	scriptTimeout = 5 * time.Minute
	// serveTimeout is how long Windows may take to give the remote its new driver.
	serveTimeout = 15 * time.Second
)

// contents are the files of the archive that are needed.
var contents = []string{
	installScript, uninstallScript, license,
	"package/" + name + ".cat", "package/" + name + ".dll", "package/" + name + ".inf",
}

// Install installs the driver of a release, in place of another version. dir is
// the directory of the programs, closed to those that are not elevated: one could
// otherwise change the scripts, which run elevated. After an error, no version is
// left. The caller has checked the archive.
func Install(archive []byte, dir string, out io.Writer) (err error) {
	files, err := unpack(archive)
	if err != nil {
		return err
	}
	work, err := os.MkdirTemp(dir, "filter-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	if err := write(work, files); err != nil {
		return err
	}
	kept := filepath.Join(dir, keptName)
	if err := errors.Join(os.RemoveAll(kept), write(kept, map[string][]byte{
		uninstallScript: files[uninstallScript], license: files[license],
	})); err != nil {
		return err
	}
	// Does nothing when there is nothing. The other script refuses to run twice.
	if err := runScript(filepath.Join(work, uninstallScript), out); err != nil {
		return err // kept, to try again
	}
	if err := runScript(filepath.Join(work, installScript), out); err != nil {
		if undo := runScript(filepath.Join(work, uninstallScript), out); undo != nil {
			return errors.Join(err, undo)
		}
		return errors.Join(err, os.RemoveAll(kept))
	}
	// Whether it serves is for the caller to see: Windows may want a restart.
	for deadline := time.Now().Add(serveTimeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if state, err := Detect(); err == nil && (state.Active() || !state.Paired) {
			break
		}
	}
	return nil
}

// Uninstall removes the driver if Install did install it. Windows then puts its
// own driver back.
func Uninstall(dir string, out io.Writer) error {
	kept := filepath.Join(dir, keptName)
	script := filepath.Join(kept, uninstallScript)
	if _, err := os.Stat(script); err == nil {
		if err := runScript(script, out); err != nil {
			return err
		}
	}
	return os.RemoveAll(kept)
}

func unpack(archive []byte) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, fmt.Errorf("archive of the driver: %w", err)
	}
	found := make(map[string]*zip.File)
	for _, file := range reader.File {
		// PowerShell 5 writes the paths with backslashes.
		found[strings.ReplaceAll(file.Name, `\`, "/")] = file
	}
	files := make(map[string][]byte)
	for _, name := range contents {
		file := found[name]
		if file == nil {
			return nil, fmt.Errorf("archive of the driver: %s is missing", name)
		}
		content, err := file.Open()
		if err != nil {
			return nil, err
		}
		files[name], err = io.ReadAll(content)
		if err := errors.Join(err, content.Close()); err != nil {
			return nil, fmt.Errorf("archive of the driver: %s: %w", name, err)
		}
	}
	return files, nil
}

func write(dir string, files map[string][]byte) error {
	for name, data := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func runScript(path string, out io.Writer) error {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), scriptTimeout)
	defer cancel()
	home := filepath.Join(system, `WindowsPowerShell\v1.0`)
	cmd := exec.CommandContext(ctx, filepath.Join(home, "powershell.exe"),
		"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", path)
	// Only the modules of Windows: the variable of the user may name others, such
	// as those of PowerShell 7, which this version cannot load.
	cmd.Env = append(os.Environ(), "PSModulePath="+filepath.Join(home, "Modules"))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s of the driver: %w", filepath.Base(path), err)
	}
	return nil
}
