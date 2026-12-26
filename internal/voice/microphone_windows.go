package voice

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	winmm                = windows.NewLazySystemDLL("winmm.dll")
	procWaveInGetNumDevs = winmm.NewProc("waveInGetNumDevs")
	procWaveInOpen       = winmm.NewProc("waveInOpen")
	procWaveInPrepare    = winmm.NewProc("waveInPrepareHeader")
	procWaveInUnprepare  = winmm.NewProc("waveInUnprepareHeader")
	procWaveInAddBuffer  = winmm.NewProc("waveInAddBuffer")
	procWaveInStart      = winmm.NewProc("waveInStart")
	procWaveInReset      = winmm.NewProc("waveInReset")
	procWaveInClose      = winmm.NewProc("waveInClose")
)

// From mmeapi.h and mmsyscom.h.
const (
	waveMapper    = 0xFFFFFFFF // the default microphone, converted to our format
	callbackEvent = 0x00050000
	formatPCM     = 1
	headerDone    = 0x00000001

	badDeviceID = 2
	noDriver    = 6
)

// waveFormat is WAVEFORMATEX. Windows packs it to 18 bytes, Go pads it to 20,
// which changes nothing: the fields are at the same places.
type waveFormat struct {
	tag            uint16
	channels       uint16
	rate           uint32
	bytesPerSecond uint32
	blockAlign     uint16
	bits           uint16
	extra          uint16
}

// waveHeader is WAVEHDR.
type waveHeader struct {
	data     *int16
	length   uint32 // in bytes
	recorded uint32
	user     uintptr
	flags    uint32
	loops    uint32
	next     uintptr
	reserved uintptr
}

const (
	waveBuffers = 6
	waveSamples = Rate / 20 // 50 ms
)

// pcMicrophone is the default microphone of Windows.
type pcMicrophone struct{}

func (pcMicrophone) Name() string { return "pc" }

func (pcMicrophone) Record(ctx context.Context, emit func([]int16)) error {
	// Windows may hide a refusal behind silence or another error.
	if microphoneDenied() {
		return &Error{Code: MicrophoneBlocked}
	}
	if n, _, _ := procWaveInGetNumDevs.Call(); n == 0 {
		return &Error{Code: NoMicrophone}
	}
	event, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(event)

	format := waveFormat{tag: formatPCM, channels: 1, rate: Rate, bytesPerSecond: Rate * 2, blockAlign: 2, bits: 16}
	var device windows.Handle
	r, _, _ := procWaveInOpen.Call(uintptr(unsafe.Pointer(&device)), waveMapper,
		uintptr(unsafe.Pointer(&format)), uintptr(event), 0, callbackEvent)
	switch r {
	case 0:
	case badDeviceID, noDriver:
		return &Error{NoMicrophone, waveError("waveInOpen", r)}
	default:
		return waveError("waveInOpen", r)
	}
	defer func() { _, _, _ = procWaveInClose.Call(uintptr(device)) }()

	// Windows writes to them between the calls.
	headers := new([waveBuffers]waveHeader)
	samples := new([waveBuffers][waveSamples]int16)
	var pin runtime.Pinner
	defer pin.Unpin()
	pin.Pin(headers)
	pin.Pin(samples)

	call := func(name string, proc *windows.LazyProc, h *waveHeader) error {
		if r, _, _ := proc.Call(uintptr(device), uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h)); r != 0 {
			return waveError(name, r)
		}
		return nil
	}
	defer func() {
		// The reset gives every buffer back; only then may they go.
		_, _, _ = procWaveInReset.Call(uintptr(device))
		for i := range headers {
			_ = call("waveInUnprepareHeader", procWaveInUnprepare, &headers[i])
		}
	}()
	for i := range headers {
		h := &headers[i]
		h.data, h.length = &samples[i][0], waveSamples*2
		if err := call("waveInPrepareHeader", procWaveInPrepare, h); err != nil {
			return err
		}
		if err := call("waveInAddBuffer", procWaveInAddBuffer, h); err != nil {
			return err
		}
	}
	if r, _, _ := procWaveInStart.Call(uintptr(device)); r != 0 {
		return waveError("waveInStart", r)
	}
	emit(nil)

	for next := 0; ctx.Err() == nil; {
		if _, err := windows.WaitForSingleObject(event, 100); err != nil {
			return err
		}
		for ctx.Err() == nil {
			h := &headers[next]
			if atomic.LoadUint32(&h.flags)&headerDone == 0 { // set by Windows
				break
			}
			emit(samples[next][:h.recorded/2])
			if err := call("waveInAddBuffer", procWaveInAddBuffer, h); err != nil {
				return err // unplugged
			}
			next = (next + 1) % waveBuffers
		}
	}
	return nil
}

func waveError(name string, code uintptr) error {
	return fmt.Errorf("%s: MMSYSERR %d", name, code)
}

// microphoneDenied reads what Windows Settings > Privacy > Microphone says of
// programs that do not come from the store.
func microphoneDenied() bool {
	const path = `SOFTWARE\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone`
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, name := range []string{path, path + `\NonPackaged`} {
			key, err := registry.OpenKey(root, name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			value, _, err := key.GetStringValue("Value")
			_ = key.Close()
			if err == nil && value == "Deny" {
				return true
			}
		}
	}
	return false
}
