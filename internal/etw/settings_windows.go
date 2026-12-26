package etw

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows/registry"
)

const bthPortParameters = `SYSTEM\CurrentControlSet\Services\BthPort\Parameters`

// minEventBytes leaves ample room for an 11-byte frame and its event header.
const minEventBytes = 0x100

// CheckBluetoothTracing reports whether Windows is set to keep the content of
// HID reports in its Bluetooth trace. It cannot tell whether Windows has been
// restarted since the setting changed.
func CheckBluetoothTracing() error {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, bthPortParameters, registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("open HKLM\\%s: %w", bthPortParameters, err)
	}
	defer key.Close()
	return checkSettings(func(name string) (uint64, bool, error) {
		value, _, err := key.GetIntegerValue(name)
		if errors.Is(err, registry.ErrNotExist) {
			return 0, false, nil
		}
		return value, err == nil, err
	})
}

// tracingValues are those of the Microsoft Bluetooth debugging tools.
var tracingValues = []struct {
	name  string
	value uint32
}{
	{"EtwLogSensitiveData", 1},
	{"MaxEtwBytes", 0x400},
	{"EtwDropLargeEvents", 0},
}

// SetBluetoothTracing applies the settings, or restores the Windows default by
// removing them. Windows reads them when it starts. Either way, it withdraws
// AllowStopTracing: the last explicit choice wins.
func SetBluetoothTracing(enabled bool) error {
	if enabled && CheckBluetoothTracing() != nil {
		if err := markRestart(); err != nil {
			return err
		}
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, bthPortParameters, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open HKLM\\%s: %w", bthPortParameters, err)
	}
	defer key.Close()
	for _, v := range tracingValues {
		if enabled {
			err = key.SetDWordValue(v.name, v.value)
		} else if err = key.DeleteValue(v.name); errors.Is(err, registry.ErrNotExist) {
			err = nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", v.name, err)
		}
	}
	return forbidStopTracing()
}

// stopKey exists when the trace may be turned off once the driver has proved to
// work: TiviLauncher turned it on, or the user agreed.
const stopKey = `SOFTWARE\TiviLauncherStopTracing`

// AllowStopTracing lets StopTracingIfAllowed turn the trace off.
func AllowStopTracing() error {
	key, _, err := registry.CreateKey(registry.LOCAL_MACHINE, stopKey, registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("create HKLM\\%s: %w", stopKey, err)
	}
	return key.Close()
}

func forbidStopTracing() error {
	if err := registry.DeleteKey(registry.LOCAL_MACHINE, stopKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("delete HKLM\\%s: %w", stopKey, err)
	}
	return nil
}

// StopTracingIfAllowed turns the trace off, once, and reports whether it did.
func StopTracingIfAllowed() (bool, error) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, stopKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	_ = key.Close()
	return true, SetBluetoothTracing(false)
}

func checkSettings(read func(name string) (value uint64, found bool, err error)) error {
	sensitive, _, err := read("EtwLogSensitiveData")
	if err != nil {
		return fmt.Errorf("read EtwLogSensitiveData: %w", err)
	}
	if sensitive != 1 {
		return errors.New("EtwLogSensitiveData is not 1: Windows masks the remote's reports")
	}
	size, found, err := read("MaxEtwBytes")
	if err != nil {
		return fmt.Errorf("read MaxEtwBytes: %w", err)
	}
	if !found || size < minEventBytes {
		return fmt.Errorf("MaxEtwBytes must be at least %#x: Windows truncates Bluetooth events", minEventBytes)
	}
	return nil
}
