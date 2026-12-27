// Package sound turns the sound of one program off and on, as the volume mixer
// of Windows does.
package sound

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procCoCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")

	clsidDeviceEnumerator = windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidDeviceEnumerator   = windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidSessionManager     = windows.GUID{Data1: 0x77AA99A0, Data2: 0x1BD6, Data3: 0x484F, Data4: [8]byte{0x8B, 0xC7, 0x2C, 0x65, 0x4C, 0x9A, 0x9B, 0x6F}}
	iidSessionControl     = windows.GUID{Data1: 0xBFB7FF88, Data2: 0x7239, Data3: 0x4FC9, Data4: [8]byte{0x8F, 0xA2, 0x07, 0xC9, 0x50, 0xBE, 0x9C, 0x6D}}
	iidMeter              = windows.GUID{Data1: 0xC02216F6, Data2: 0x8C67, Data3: 0x4B5B, Data4: [8]byte{0x9D, 0x00, 0xD0, 0x08, 0xE7, 0x3E, 0x00, 0x64}}
	iidSimpleVolume       = windows.GUID{Data1: 0x87CE5498, Data2: 0x68D6, Data3: 0x44E5, Data4: [8]byte{0x92, 0x15, 0x6D, 0xA4, 0x7E, 0xF8, 0x83, 0xD8}}
)

// Vtable slots, mostly from mmdeviceapi.h, audiopolicy.h and audioclient.h.
const (
	slotQueryInterface = 0
	slotRelease        = 2

	slotGetDefaultEndpoint = 4 // IMMDeviceEnumerator
	slotActivate           = 3 // IMMDevice

	slotGetSessions  = 5  // IAudioSessionManager2
	slotGetCount     = 3  // IAudioSessionEnumerator
	slotGetSession   = 4  // the same
	slotGetProcessID = 14 // IAudioSessionControl2
	slotSetMute      = 5  // ISimpleAudioVolume
	slotGetPeak      = 3  // IAudioMeterInformation, from endpointvolume.h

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

func (o *object) as(iid *windows.GUID) (out *object, err error) {
	err = o.call("QueryInterface", slotQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, err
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

// Mute turns the sound of the program exe off or on, that of the programs it
// started included, and returns how many audio sessions it found. There is none
// before the program first plays something.
//
// Windows remembers the choice for the next session of the same kind, even after
// a restart: turn the sound on again when done.
func Mute(exe string, muted bool) (found int, err error) {
	var value uintptr
	if muted {
		value = 1
	}
	exe = filepath.Clean(exe)
	err = eachSession(func(session *object, pid uint32) error {
		if !runs(pid, exe, lookUp) {
			return nil
		}
		volume, err := session.as(&iidSimpleVolume)
		if err != nil {
			return err
		}
		defer volume.release()
		if err := volume.call("SetMute", slotSetMute, value, 0); err != nil {
			return err
		}
		found++
		return nil
	})
	return found, err
}

// silence is under what a program that plays nothing may leave.
const silence = 0.0005

// Heard reports whether the program exe, or one that it started, makes a sound right now.
// Between two words of a film, none does.
func Heard(exe string) (heard bool, err error) {
	exe = filepath.Clean(exe)
	err = eachSession(func(session *object, pid uint32) error {
		if heard || !runs(pid, exe, lookUp) {
			return nil
		}
		meter, err := session.as(&iidMeter)
		if err != nil {
			return err
		}
		defer meter.release()
		var peak float32
		if err := meter.call("GetPeakValue", slotGetPeak, uintptr(unsafe.Pointer(&peak))); err != nil {
			return err
		}
		heard = peak > silence
		return nil
	})
	return heard, err
}

// eachSession calls f for every audio session of the default output, silent ones
// included. An error does not stop it.
func eachSession(f func(session *object, pid uint32) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE, already initialised, is reported as an error but must be undone.
	if err := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED); err != nil && !errors.Is(err, syscall.Errno(1)) {
		return fmt.Errorf("CoInitializeEx: %w", err)
	}
	defer windows.CoUninitialize()

	var enumerator, device, manager, sessions *object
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
	if err := device.call("Activate", slotActivate, uintptr(unsafe.Pointer(&iidSessionManager)),
		clsctxAll, 0, uintptr(unsafe.Pointer(&manager))); err != nil {
		return err
	}
	defer manager.release()
	if err := manager.call("GetSessionEnumerator", slotGetSessions, uintptr(unsafe.Pointer(&sessions))); err != nil {
		return err
	}
	defer sessions.release()
	var count int32
	if err := sessions.call("GetCount", slotGetCount, uintptr(unsafe.Pointer(&count))); err != nil {
		return err
	}
	var errs []error
	for i := range count {
		errs = append(errs, visit(sessions, i, f))
	}
	return errors.Join(errs...)
}

func visit(sessions *object, index int32, f func(session *object, pid uint32) error) error {
	var control *object
	if err := sessions.call("GetSession", slotGetSession, uintptr(index), uintptr(unsafe.Pointer(&control))); err != nil {
		return err
	}
	defer control.release()
	session, err := control.as(&iidSessionControl)
	if err != nil {
		return err
	}
	defer session.release()
	var pid uint32
	if err := session.call("GetProcessId", slotGetProcessID, uintptr(unsafe.Pointer(&pid))); err != nil {
		return err
	}
	return f(session, pid)
}

// process is what tells programs and their parents apart.
type process struct {
	image   string
	parent  uint32
	started int64 // in any unit
}

// games is where Steam keeps them, in any of its libraries.
const games = `\steamapps\common\`

// Belongs reports whether a process is one of the program exe: itself, one that it
// started, or a game when it is Steam.
func Belongs(pid uint32, exe string) bool { return runs(pid, filepath.Clean(exe), lookUp) }

// runs reports whether a process, or one that it descends from, runs exe. A game of
// Steam is known by its folder too: what started it may have ended since. Windows gives
// the identifiers of the dead to new processes, so a parent younger than its child is
// not its parent.
func runs(pid uint32, exe string, look func(pid uint32) (process, error)) bool {
	steam := strings.EqualFold(filepath.Base(exe), "steam.exe")
	var child process
	for depth := 0; pid != 0 && depth < 16; depth++ {
		p, err := look(pid)
		if err != nil || (depth > 0 && p.started > child.started) {
			return false
		}
		if strings.EqualFold(p.image, exe) || steam && strings.Contains(strings.ToLower(p.image), games) {
			return true
		}
		pid, child = p.parent, p
	}
	return false
}

func lookUp(pid uint32) (process, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return process{}, err
	}
	defer windows.CloseHandle(handle)
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return process{}, err
	}
	var basic windows.PROCESS_BASIC_INFORMATION
	if err := windows.NtQueryInformationProcess(handle, windows.ProcessBasicInformation,
		unsafe.Pointer(&basic), uint32(unsafe.Sizeof(basic)), nil); err != nil {
		return process{}, err
	}
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return process{}, err
	}
	return process{windows.UTF16ToString(buffer[:size]), uint32(basic.InheritedFromUniqueProcessId), creation.Nanoseconds()}, nil
}
