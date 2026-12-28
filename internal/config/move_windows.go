package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"tivilauncher/internal/folders"
)

const oldName = "TvShell"

// MoveOldFiles gives the settings and the sessions of the program, which used to
// be called TvShell, their new place.
func MoveOldFiles() error {
	roaming, err := folders.Config()
	if err != nil {
		return err
	}
	local, err := folders.Data()
	if err != nil {
		return err
	}
	return errors.Join(moveOld(roaming), moveOld(local))
}

// moveOld leaves what exists in the new place, and may be called again.
func moveOld(parent string) error {
	old, next := filepath.Join(parent, oldName), filepath.Join(parent, "TiviLauncher")
	entries, err := os.ReadDir(old)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(next, 0o700); err != nil {
		return err
	}
	var errs []error
	for _, entry := range entries {
		to := filepath.Join(next, entry.Name())
		if _, err := os.Stat(to); errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, os.Rename(filepath.Join(old, entry.Name()), to))
		}
	}
	_ = os.Remove(old) // if it is empty
	return errors.Join(errs...)
}
