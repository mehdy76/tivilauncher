package shell

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const valueName = "Shell"

// setting is the per-account value telling Windows what to run instead of the
// desktop. Without it the desktop runs.
type setting struct{ path string }

var winlogon = setting{`Software\Microsoft\Windows NT\CurrentVersion\Winlogon`}

// get returns an empty string when there is no value.
func (s setting) get() (string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, s.path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("open %s: %w", s.path, err)
	}
	defer key.Close()
	value, _, err := key.GetStringValue(valueName)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return value, err
}

func (s setting) set(value string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, s.path, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open %s: %w", s.path, err)
	}
	defer key.Close()
	return key.SetStringValue(valueName, value)
}

func (s setting) clear() error {
	key, err := registry.OpenKey(registry.CURRENT_USER, s.path, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open %s: %w", s.path, err)
	}
	defer key.Close()
	if err := key.DeleteValue(valueName); !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func isOurs(value string) bool {
	return strings.Contains(strings.ToLower(value), "tivilauncher-shell")
}

// suspended runs f while Windows believes that the desktop is the shell.
// Started otherwise, explorer.exe opens a folder instead of the desktop. A power
// cut meanwhile leaves the desktop in place, the safe side. wanted tells whether
// to put the value back: the user may have uninstalled in the meantime.
func (s setting) suspended(wanted func() bool, f func() error) error {
	value, err := s.get()
	if err != nil || !isOurs(value) {
		return errors.Join(err, f())
	}
	if err := s.clear(); err != nil {
		return errors.Join(err, f())
	}
	err = f()
	if !wanted() {
		return err
	}
	return errors.Join(err, s.set(value))
}
