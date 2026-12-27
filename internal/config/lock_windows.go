package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// Far more than a change takes.
const lockTimeout = 5 * time.Second

// lock keeps the other programs from changing the file at path: the TV and the window of
// the PC may both do it. Windows lets it go when the program ends, even after a crash.
func lock(path string) (release func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	name, err := windows.UTF16PtrFromString(path + ".lock")
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(lockTimeout); ; time.Sleep(10 * time.Millisecond) {
		// Shared with nobody, and gone with its handle.
		file, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.CREATE_ALWAYS,
			windows.FILE_ATTRIBUTE_TEMPORARY|windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
		if err == nil {
			return func() { _ = windows.CloseHandle(file) }, nil
		}
		// Denied for a moment, while Windows deletes the previous one.
		busy := errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_DELETE_PENDING)
		if !busy || time.Now().After(deadline) {
			return nil, fmt.Errorf("lock %s: %w", path, err)
		}
	}
}
