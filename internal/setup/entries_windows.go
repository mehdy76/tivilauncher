package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"tivilauncher/internal/programs"
)

// uninstallKey is what "Installed apps" in the Windows settings reads.
const uninstallKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\TiviLauncher`

// shortcuts are those of the Start menu, by name.
var shortcuts = map[string]string{
	"TiviLauncher.lnk":            programs.Launcher,
	"Configurer TiviLauncher.lnk": programs.Config,
}

// desktopShortcut is on the desktop of all accounts: another administrator may
// install for the account of the TV.
const desktopShortcut = "TiviLauncher.lnk"

func desktopShortcutPath() (string, error) {
	desktop, err := windows.KnownFolderPath(windows.FOLDERID_PublicDesktop, 0)
	return filepath.Join(desktop, desktopShortcut), err
}

// OnDesktop reports whether the shortcut is there.
func OnDesktop() bool {
	path, err := desktopShortcutPath()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func addDesktopShortcut(dir string) error {
	path, err := desktopShortcutPath()
	if err != nil {
		return err
	}
	return createShortcut(path, filepath.Join(dir, programs.Launcher))
}

func shortcutDir() (string, error) {
	return windows.KnownFolderPath(windows.FOLDERID_CommonPrograms, 0)
}

// addToWindows makes the programs appear in the Start menu and in the list of
// installed applications.
func addToWindows(dir, version string) error {
	return errors.Join(addShortcuts(dir), addUninstall(dir, version))
}

func addUninstall(dir, version string) error {
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	config := filepath.Join(dir, programs.Config)
	errs := []error{key.SetDWordValue("NoModify", 1), key.SetDWordValue("NoRepair", 1)}
	for name, value := range map[string]string{
		"DisplayName":     "TiviLauncher",
		"DisplayVersion":  version,
		"DisplayIcon":     config,
		"InstallLocation": dir,
		"Publisher":       "TiviLauncher",
		"UninstallString": `"` + config + `" --uninstall`,
	} {
		errs = append(errs, key.SetStringValue(name, value))
	}
	return errors.Join(errs...)
}

// updateVersion changes the one that Windows shows.
func updateVersion(version string) error {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, uninstallKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue("DisplayVersion", version)
}

func addShortcuts(dir string) error {
	menu, err := shortcutDir()
	if err != nil {
		return err
	}
	for name, program := range shortcuts {
		if err := createShortcut(filepath.Join(menu, name), filepath.Join(dir, program)); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

// withObject creates an object of Windows by name, for the time of the action.
func withObject(name string, action func(*ole.IDispatch) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var code *ole.OleError
		if !errors.As(err, &code) || code.Code() != uintptr(windows.S_FALSE) {
			return err
		}
	}
	defer ole.CoUninitialize()
	object, err := oleutil.CreateObject(name)
	if err != nil {
		return err
	}
	defer object.Release()
	host, err := object.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer host.Release()
	return action(host)
}

func createShortcut(path, target string) error {
	return withObject("WScript.Shell", func(host *ole.IDispatch) error {
		made, err := oleutil.CallMethod(host, "CreateShortcut", path)
		if err != nil {
			return err
		}
		link := made.ToIDispatch()
		defer link.Release()
		for name, value := range map[string]string{"TargetPath": target, "WorkingDirectory": filepath.Dir(target)} {
			if _, err := oleutil.PutProperty(link, name, value); err != nil {
				return err
			}
		}
		_, err = oleutil.CallMethod(link, "Save")
		return err
	})
}

func removeFromWindows() error {
	menu, err := shortcutDir()
	if err != nil {
		return err
	}
	desktop, err := desktopShortcutPath()
	if err != nil {
		return err
	}
	errs := []error{ignoreMissing(os.Remove(desktop))}
	for name := range shortcuts {
		errs = append(errs, ignoreMissing(os.Remove(filepath.Join(menu, name))))
	}
	if err := registry.DeleteKey(registry.LOCAL_MACHINE, uninstallKey); !errors.Is(err, registry.ErrNotExist) {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// removeProgram deletes a program, or puts it aside until the next restart if it
// runs: the one that uninstalls is among them.
func removeProgram(path string) (later bool, err error) {
	if err := ignoreMissing(os.Remove(path)); err == nil {
		return false, nil
	}
	aside := path + replacedSuffix
	_ = os.Remove(aside)
	if err := os.Rename(path, aside); err != nil {
		return false, err
	}
	return true, removeOnRestart(aside)
}

func removeOnRestart(path string) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(name, nil, windows.MOVEFILE_DELAY_UNTIL_REBOOT)
}

// isSID tells an account identifier from a name.
func isSID(user string) bool { return strings.HasPrefix(user, "S-1-") }
