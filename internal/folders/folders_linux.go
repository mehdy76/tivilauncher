// Package folders says where TiviLauncher keeps the files of the user. Neither
// path of Config and Data ends with "TiviLauncher": the caller adds it.
package folders

import (
	"errors"
	"os"
	"path/filepath"
)

// Config is the folder of the settings, $XDG_CONFIG_HOME or ~/.config.
func Config() (string, error) { return os.UserConfigDir() }

// Data is the folder of everything else, $XDG_DATA_HOME or ~/.local/share. Not the
// cache, which may be emptied: it holds accounts.
func Data() (string, error) {
	if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
		if !filepath.IsAbs(dir) {
			return "", errors.New("path in $XDG_DATA_HOME is relative")
		}
		return dir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}

// Runtime is the folder of the sockets and the locks, which it creates. It is
// emptied when the user logs out. Only the user reads it.
func Runtime() (string, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(base) {
		return "", errors.New("$XDG_RUNTIME_DIR is not set")
	}
	dir := filepath.Join(base, "tivilauncher")
	return dir, os.MkdirAll(dir, 0o700)
}
