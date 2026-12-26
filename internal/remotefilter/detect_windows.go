// Package remotefilter finds, installs and removes xiaomi-remote-filter, the
// driver that lets any program read the remote:
// https://github.com/mehdy76/xiaomi-remote-filter
package remotefilter

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

const (
	name = "xiaomi-remote-filter" // of the package, its provider and its files

	enumerator = "BTHLEDEVICE"
	// The HID service of the remote. Its node stays while the remote sleeps, unlike
	// that of the HID device below it.
	servicePrefix = `BTHLEDEVICE\{00001812-0000-1000-8000-00805F9B34FB}_DEV_VID&012717_PID&32B2`
)

var (
	driverProperties = windows.DEVPROPGUID{
		Data1: 0xa8b865dd, Data2: 0x2e3d, Data3: 0x4094,
		Data4: [8]byte{0xad, 0x97, 0xe5, 0x93, 0xa7, 0x0c, 0x75, 0xd6},
	}
	driverVersion  = windows.DEVPROPKEY{FmtID: driverProperties, PID: 3}
	driverProvider = windows.DEVPROPKEY{FmtID: driverProperties, PID: 9}
)

// State tells which driver serves the remote.
type State struct {
	Paired  bool
	Version string // of the filter, empty if another driver serves the remote
}

// Active reports whether the filter serves the remote.
func (s State) Active() bool { return s.Version != "" }

// Detect looks at the paired remote. It needs no rights.
func Detect() (State, error) {
	// A remote paired earlier may have left a node behind: those that are present
	// come first. There is none while Bluetooth is off.
	state, err := detect(windows.DIGCF_ALLCLASSES | windows.DIGCF_PRESENT)
	if err != nil || state.Paired {
		return state, err
	}
	return detect(windows.DIGCF_ALLCLASSES)
}

func detect(flags windows.DIGCF) (state State, err error) {
	devices, err := windows.SetupDiGetClassDevsEx(nil, enumerator, 0, flags, 0, "")
	if errors.Is(err, windows.ERROR_INVALID_DATA) {
		return State{}, nil // this PC never saw a Bluetooth LE device
	}
	if err != nil {
		return State{}, fmt.Errorf("list the Bluetooth devices: %w", err)
	}
	defer devices.Close()
	for i := 0; ; i++ {
		device, err := devices.EnumDeviceInfo(i)
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			return state, nil
		}
		if err != nil {
			return State{}, fmt.Errorf("list the Bluetooth devices: %w", err)
		}
		id, err := devices.DeviceInstanceID(device)
		if err != nil || !isRemote(id) {
			continue
		}
		state.Paired = true
		// Both are missing while Windows installs a driver.
		provider, _ := windows.SetupDiGetDeviceProperty(devices, device, &driverProvider)
		version, _ := windows.SetupDiGetDeviceProperty(devices, device, &driverVersion)
		if provider, _ := provider.(string); provider == name {
			state.Version, _ = version.(string)
		}
	}
}

func isRemote(instanceID string) bool {
	return strings.HasPrefix(strings.ToUpper(instanceID), servicePrefix)
}

// Installed returns the version of the package that Windows holds, empty if there
// is none. Windows gives it to a remote that is paired later, but only Detect
// tells whether it serves.
func Installed() string {
	windowsDir, err := windows.GetSystemWindowsDirectory()
	if err != nil {
		return ""
	}
	files, _ := filepath.Glob(filepath.Join(windowsDir, "INF", "oem*.inf"))
	for _, file := range files {
		if data, err := os.ReadFile(file); err == nil {
			if version := infVersion(data); version != "" {
				return version
			}
		}
	}
	return ""
}

// infVersion returns the version in an INF, empty if it is not that of the filter.
func infVersion(inf []byte) string {
	if !bytes.Contains(inf, []byte(name+".cat")) {
		return ""
	}
	for lines := bufio.NewScanner(bytes.NewReader(inf)); lines.Scan(); {
		key, value, _ := strings.Cut(lines.Text(), "=")
		if strings.EqualFold(strings.TrimSpace(key), "DriverVer") {
			_, version, _ := strings.Cut(value, ",") // after the date
			return strings.TrimSpace(version)
		}
	}
	return ""
}

// Serves reports whether the filter serves the remote, or will as soon as one is
// paired, and its version.
func Serves() (version string, ok bool) {
	state, err := Detect()
	if err != nil {
		return "", false
	}
	version = state.Version
	if !state.Paired {
		version = Installed()
	}
	return version, version != ""
}

// Older reports whether a driver of that version, like 1.0.0.0, comes before a
// release, like 1.0.1. One newer than the release is left alone.
func Older(version, release string) bool {
	return slices.Compare(numbers(version), numbers(release+".0")) < 0
}

func numbers(version string) (parts []int) {
	for part := range strings.SplitSeq(version, ".") {
		n, _ := strconv.Atoi(part)
		parts = append(parts, n)
	}
	return parts
}
