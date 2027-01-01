// Package volume changes the volume of the default audio output. The desktop
// normally handles the volume keys; without it, somebody else has to.
package volume

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/signal"
)

var (
	procCoCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

	clsidDeviceEnumerator = windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidDeviceEnumerator   = windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidEndpointVolume     = windows.GUID{Data1: 0x5CDF2C82, Data2: 0x841E, Data3: 0x4546, Data4: [8]byte{0x97, 0x22, 0x0C, 0xF7, 0x40, 0x78, 0x22, 0x9A}}
)

// Vtable slots, from mmdeviceapi.h and endpointvolume.h.
const (
	slotRelease = 2

	slotGetDefaultEndpoint = 4 // IMMDeviceEnumerator
	slotActivate           = 3 // IMMDevice

	slotSetLevel    = 7 // IAudioEndpointVolume, as on the slider of Windows
	slotGetLevel    = 9
	slotSetMute     = 14
	slotGetMute     = 15
	slotGetStepInfo = 16
	slotStepUp      = 17
	slotStepDown    = 18

	clsctxAll   = 0x17
	flowRender  = 0
	roleConsole = 0
)

// object is a COM object: a pointer to its table of methods.
type object struct{ vtable *[32]uintptr }

// The directive keeps the variables whose addresses are in args in place.
//
//go:uintptrescapes
func (o *object) call(name string, slot int, args ...uintptr) error {
	result, _, _ := syscall.SyscallN(o.vtable[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return check(name, result)
}

func (o *object) release() {
	_, _, _ = syscall.SyscallN(o.vtable[slotRelease], uintptr(unsafe.Pointer(o)))
}

func check(name string, result uintptr) error {
	if int32(result) < 0 {
		return fmt.Errorf("%s: %w", name, syscall.Errno(uint32(result)))
	}
	return nil
}

// Step raises or lowers the volume by one step, like the keys do. Raising it
// also turns the sound back on.
func Step(up bool) error {
	return told(func(endpoint *object) error {
		if !up {
			return endpoint.call("VolumeStepDown", slotStepDown, 0)
		}
		return errors.Join(
			endpoint.call("VolumeStepUp", slotStepUp, 0),
			endpoint.call("SetMute", slotSetMute, 0, 0),
		)
	})
}

// Set chooses the volume, in percent, and turns the sound back on unless it is 0.
func Set(percent int) error {
	if percent < 0 || percent > 100 {
		return fmt.Errorf("volume: %d %% is out of range", percent)
	}
	return told(func(endpoint *object) error {
		if err := endpoint.setLevel(float32(percent) / 100); err != nil || percent == 0 {
			return err
		}
		return endpoint.call("SetMute", slotSetMute, 0, 0)
	})
}

// Level is the volume, from 0 to 1.
func Level() (level float32, err error) {
	err = withEndpoint(func(endpoint *object) error {
		return endpoint.call("GetMasterVolumeLevelScalar", slotGetLevel, uintptr(unsafe.Pointer(&level)))
	})
	return level, err
}

// Read is the volume, from 0 to 1, and whether the sound is off, in one go.
func Read() (level float32, muted bool, err error) {
	err = withEndpoint(func(endpoint *object) error {
		var off int32
		err := errors.Join(
			endpoint.call("GetMasterVolumeLevelScalar", slotGetLevel, uintptr(unsafe.Pointer(&level))),
			endpoint.call("GetMute", slotGetMute, uintptr(unsafe.Pointer(&off))),
		)
		muted = off != 0
		return err
	})
	return level, muted, err
}

// SetLevel is Set, from 0 to 1, without turning a muted sound back on nor showing it.
func SetLevel(level float32) error {
	if !(level >= 0 && level <= 1) {
		return fmt.Errorf("volume: level %v is out of range", level)
	}
	return withEndpoint(func(endpoint *object) error { return endpoint.setLevel(level) })
}

func (o *object) setLevel(level float32) error {
	return o.call("SetMasterVolumeLevelScalar", slotSetLevel, uintptr(math.Float32bits(level)), 0)
}

// ToggleMute turns the sound off, or back on.
func ToggleMute() error {
	return told(func(endpoint *object) error {
		var muted int32
		if err := endpoint.call("GetMute", slotGetMute, uintptr(unsafe.Pointer(&muted))); err != nil {
			return err
		}
		return endpoint.call("SetMute", slotSetMute, uintptr(1-min(muted, 1)), 0)
	})
}

// changedEvent says that the user changed the volume with TiviLauncher, in any of its
// programs. The launcher shows it: Windows only does for the keys that it handles.
const changedEvent = `Local\TiviLauncherVolumeChanged`

// OnChange calls changed after each change, or several of them, until ctx ends.
func OnChange(ctx context.Context, changed func()) error {
	return signal.Listen(ctx, changedEvent, changed)
}

// told makes a change, and says so.
func told(change func(endpoint *object) error) error {
	err := withEndpoint(change)
	if err == nil {
		_ = signal.Send(changedEvent) // the launcher may not run
	}
	return err
}

// withEndpoint looks the output up each time: it changes with the TV's state.
func withEndpoint(f func(endpoint *object) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE, already initialised, is reported as an error but must be undone.
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && !errors.Is(err, syscall.Errno(1)) {
		return fmt.Errorf("CoInitializeEx: %w", err)
	}
	defer windows.CoUninitialize()

	var enumerator, device, endpoint *object
	result, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidDeviceEnumerator)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidDeviceEnumerator)), uintptr(unsafe.Pointer(&enumerator)))
	if err := check("CoCreateInstance", result); err != nil {
		return err
	}
	defer enumerator.release()
	if err := enumerator.call("GetDefaultAudioEndpoint", slotGetDefaultEndpoint,
		flowRender, roleConsole, uintptr(unsafe.Pointer(&device))); err != nil {
		return err
	}
	defer device.release()
	if err := device.call("Activate", slotActivate, uintptr(unsafe.Pointer(&iidEndpointVolume)),
		clsctxAll, 0, uintptr(unsafe.Pointer(&endpoint))); err != nil {
		return err
	}
	defer endpoint.release()
	return f(endpoint)
}
