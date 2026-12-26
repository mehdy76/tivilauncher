package remotemic

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The microphone of the Xiaomi remote 2717:32B2, through the driver
// xiaomi-remote-filter 1.1.0 or later: a HID collection of its own.
var (
	hid                = windows.NewLazySystemDLL("hid.dll")
	procSetFeature     = hid.NewProc("HidD_SetFeature")
	procSetBuffers     = hid.NewProc("HidD_SetNumInputBuffers")
	procGetPreparsed   = hid.NewProc("HidD_GetPreparsedData")
	procFreePreparsed  = hid.NewProc("HidD_FreePreparsedData")
	procGetCaps        = hid.NewProc("HidP_GetCaps")
	hidDeviceInterface = windows.GUID{Data1: 0x4d1e55b2, Data2: 0xf16f, Data3: 0x11cf, Data4: [8]byte{0x88, 0xcb, 0x00, 0x11, 0x11, 0x00, 0x00, 0x30}}
)

const (
	filterRemote  = "VID&012717_PID&32B2"
	filterReport  = 6           // of the sound
	filterSize    = 22          // report, sequence number, 20 bytes of ADPCM
	filterBuffers = 512         // over a second of sound
	filterGain    = 7           // the remote records quietly
	filterFirst   = time.Second // to wait for the first packet
	filterIdle    = 200 * time.Millisecond
	hidpSuccess   = 0x00110000
)

// filterCommand starts or stops the microphone. The driver refuses to start it
// unless the button is held, and stops it by itself when it is released.
func filterCommand(h windows.Handle, on bool) error {
	report := [21]byte{0: 4, 4: 0x80}
	if on {
		report[5] = 1
	}
	if ok, _, err := procSetFeature.Call(uintptr(h), uintptr(unsafe.Pointer(&report)), unsafe.Sizeof(report)); ok == 0 {
		return fmt.Errorf("HidD_SetFeature: %w", err)
	}
	return nil
}

func isFilterMicrophone(h windows.Handle) bool {
	var data uintptr
	if ok, _, _ := procGetPreparsed.Call(uintptr(h), uintptr(unsafe.Pointer(&data))); ok == 0 {
		return false
	}
	defer func() { _, _, _ = procFreePreparsed.Call(data) }()
	var caps [32]uint16 // HIDP_CAPS: usage, usage page...
	r, _, _ := procGetCaps.Call(data, uintptr(unsafe.Pointer(&caps)))
	return uint32(r) == hidpSuccess && caps[1] == 0xFF00 && caps[0] == 1
}

// openFilter returns two handles: Windows makes the calls on one that is not
// overlapped wait for each other.
func openFilter() (commands, sound windows.Handle, err error) {
	paths, err := windows.CM_Get_Device_Interface_List("", &hidDeviceInterface, windows.CM_GET_DEVICE_INTERFACE_LIST_PRESENT)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: %w", ErrAbsent, err)
	}
	for _, path := range paths {
		if !strings.Contains(strings.ToUpper(path), filterRemote) {
			continue
		}
		name, err := windows.UTF16PtrFromString(path)
		if err != nil {
			continue
		}
		open := func(flags uint32) (windows.Handle, error) {
			return windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
				windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, flags, 0)
		}
		commands, err := open(0)
		if err != nil {
			continue
		}
		if isFilterMicrophone(commands) {
			sound, err := open(windows.FILE_FLAG_OVERLAPPED)
			if err == nil {
				return commands, sound, nil
			}
		}
		_ = windows.CloseHandle(commands)
	}
	return 0, 0, ErrAbsent
}

// recordFilter gives sound at 16 kHz until ctx ends or the button is released. It
// must be called while the button is held.
func recordFilter(ctx context.Context, emit func([]int16)) (lost int, err error) {
	commands, sound, err := openFilter()
	if err != nil {
		return 0, err
	}
	defer func() { _ = windows.CloseHandle(commands) }()
	defer func() { _ = windows.CloseHandle(sound) }()
	_, _, _ = procSetBuffers.Call(uintptr(sound), filterBuffers)
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = windows.CloseHandle(event) }()

	in := &filterRead{}
	var pinner runtime.Pinner // Windows writes to it between our calls
	pinner.Pin(in)
	defer pinner.Unpin()
	if err := filterCommand(commands, true); err != nil {
		return 0, err
	}
	defer func() { _ = filterCommand(commands, false) }()

	var decoder decoder
	var expected byte
	heard := false
	for ctx.Err() == nil {
		wait := filterFirst
		if heard {
			wait = filterIdle
		}
		n, err := in.next(sound, event, wait)
		report := &in.report
		if errors.Is(err, errSilent) && heard {
			return lost, nil // the button was released
		}
		if err != nil {
			return lost, err
		}
		if n != filterSize || report[0] != filterReport {
			continue
		}
		lost += int(report[1] - expected) // wraps after 255
		expected = report[1] + 1
		if !heard {
			heard = true
			emit(nil) // it listens
		}
		samples := decoder.decode(nil, report[2:])
		for i, s := range samples {
			samples[i] = int16(max(-32768, min(32767, int(s)*filterGain)))
		}
		emit(samples)
	}
	return lost, nil
}

type filterRead struct {
	overlapped windows.Overlapped
	report     [filterSize]byte
}

func (r *filterRead) next(h, event windows.Handle, wait time.Duration) (int, error) {
	r.overlapped = windows.Overlapped{HEvent: event}
	var n uint32
	err := windows.ReadFile(h, r.report[:], nil, &r.overlapped)
	if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
		return 0, err // the remote is gone: open again next time
	}
	if state, err := windows.WaitForSingleObject(event, uint32(wait.Milliseconds())); state != windows.WAIT_OBJECT_0 {
		_ = windows.CancelIoEx(h, &r.overlapped)
		// Until the read has really ended, Windows may still write to r.
		if windows.GetOverlappedResult(h, &r.overlapped, &n, true) == nil {
			return int(n), nil
		}
		return 0, errors.Join(errSilent, err)
	}
	if err := windows.GetOverlappedResult(h, &r.overlapped, &n, false); err != nil {
		return 0, err
	}
	return int(n), nil
}
