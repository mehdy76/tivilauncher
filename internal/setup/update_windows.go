package setup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/firewall"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/update"
)

// backupName is a directory next to the programs. It exists from the moment they
// are being replaced until the new ones have proved to work.
const backupName = "previous"

const versionName = "version" // in the backup: the one being installed

// Update replaces the installed programs, then calls works, which returns an
// error if the new ones do not. The previous programs come back after any
// failure, and after an interruption thanks to Recover.
func Update(o Options, dir, version string, files map[string][]byte, works func() error) error {
	if err := requireElevation(); err != nil {
		return err
	}
	exists, err := taskExists(TaskName)
	if err != nil {
		return err
	}
	// A bridge that did not work before is no reason to refuse the update, which
	// may well repair it.
	worked := o.Ready()
	pause := func() error { return stopTask(o, exists) }
	resume := func() error {
		if !exists {
			return nil
		}
		if err := startTask(o, dir); err != nil && worked {
			return err
		}
		return nil
	}
	removeReplaced(dir)
	if err := swap(dir, version, files, pause, resume, works); err != nil {
		return err
	}
	_ = updateVersion(version)                                // only shown by Windows
	_ = firewall.Allow(filepath.Join(dir, programs.Launcher)) // missing from older installations; without it, Windows asks
	return nil
}

func swap(dir, version string, files map[string][]byte, pause, resume, works func() error) error {
	previous := make(map[string][]byte)
	for name := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		previous[name] = data // nil if it is new
	}
	if err := backup(dir, version, previous); err != nil {
		return fmt.Errorf("keep the previous version: %w", err)
	}
	put := func(files map[string][]byte) error {
		// Whatever happens, the remote must work again.
		err := pause()
		if err == nil {
			for name, data := range files {
				path := filepath.Join(dir, name)
				if data == nil {
					err = errors.Join(err, ignoreMissing(os.Remove(path)))
				} else {
					err = errors.Join(err, retry(func() error { return replaceFile(path, data) }))
				}
			}
		}
		return errors.Join(err, resume())
	}
	err := put(files)
	if err == nil {
		err = works()
	}
	if err == nil {
		return retry(func() error { return os.RemoveAll(filepath.Join(dir, backupName)) })
	}
	if undo := put(previous); undo != nil {
		return fmt.Errorf("%w; going back also failed: %w", err, undo) // Recover will try again
	}
	return errors.Join(err, os.RemoveAll(filepath.Join(dir, backupName)))
}

func backup(dir, version string, files map[string][]byte) error {
	path := filepath.Join(dir, backupName)
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(err, errors.New("the last update was interrupted: log off and on first"))
	}
	next := path + ".new" // incomplete until renamed
	if err := errors.Join(os.RemoveAll(next), os.Mkdir(next, 0o755), writeSynced(filepath.Join(next, versionName), []byte(version))); err != nil {
		return err
	}
	for name, data := range files {
		if data == nil {
			continue
		}
		if err := writeSynced(filepath.Join(next, name), data); err != nil {
			return err
		}
	}
	return os.Rename(next, path)
}

// Interrupted reports whether an update was neither confirmed nor undone.
func Interrupted(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, backupName))
	return err == nil
}

// Recover undoes an interrupted update. The caller holds update.Installing.
func Recover(dir string) error {
	path := filepath.Join(dir, backupName)
	version, err := os.ReadFile(filepath.Join(path, versionName))
	if err != nil {
		return err
	}
	programs, err := filepath.Glob(filepath.Join(path, "*.exe"))
	if err != nil {
		return err
	}
	for _, program := range programs {
		data, err := os.ReadFile(program)
		if err != nil {
			return err
		}
		if err := retry(func() error { return replaceFile(filepath.Join(dir, filepath.Base(program)), data) }); err != nil {
			return err
		}
	}
	result := update.Result{Version: string(version), Error: "interrupted"}
	return errors.Join(result.Write(dir), os.RemoveAll(path))
}

// StopLauncher ends the launchers of this session that were installed in dir. The
// supervisor, if any, then starts the one in place.
func StopLauncher(dir string) error {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil {
		return err
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	var errs []error
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		var its uint32
		if windows.UTF16ToString(entry.ExeFile[:]) != programs.Launcher ||
			windows.ProcessIdToSessionId(entry.ProcessID, &its) != nil || its != session {
			continue
		}
		process, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if inside(process, dir) {
			errs = append(errs, windows.TerminateProcess(process, 1))
		}
		errs = append(errs, windows.CloseHandle(process))
	}
	return errors.Join(errs...)
}

// inside reports whether the program of a process is in dir. A launcher being
// developed is elsewhere.
func inside(process windows.Handle, dir string) bool {
	path := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(path))
	if err := windows.QueryFullProcessImageName(process, 0, &path[0], &size); err != nil {
		return false
	}
	return strings.EqualFold(filepath.Dir(windows.UTF16ToString(path[:size])), filepath.Clean(dir))
}
