package media

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Interface IDs, method order and enum values were read on Windows 11 build
// 26300 from C:\Windows\System32\WinMetadata\Windows.Media.winmd and
// Windows.Foundation.winmd, by .NET reflection in Windows PowerShell 5.1.
// Methods sorted by metadata token are in vtable order.
var (
	iidManagerStatics = windows.GUID{Data1: 0x2050c4ee, Data2: 0x11a0, Data3: 0x57de, Data4: [8]byte{0xae, 0xd7, 0xc9, 0x7c, 0x70, 0x33, 0x82, 0x45}}
	iidAsyncInfo      = windows.GUID{Data1: 0x00000036, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

const managerClass = "Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager"

// Vtable slots. IUnknown takes 0-2 and IInspectable 3-5.
const (
	slotQueryInterface = 0
	slotRelease        = 2

	slotStaticsRequestAsync = 6 // IGlobalSystemMediaTransportControlsSessionManagerStatics
	slotManagerGetSessions  = 7 // IGlobalSystemMediaTransportControlsSessionManager

	slotSessionAppID        = 6 // IGlobalSystemMediaTransportControlsSession
	slotSessionPlaybackInfo = 9
	slotSessionTryPlay      = 10
	slotSessionTryPause     = 11
	slotSessionTryNext      = 16
	slotSessionTryPrevious  = 17

	slotPlaybackInfoStatus = 7 // IGlobalSystemMediaTransportControlsSessionPlaybackInfo

	slotOperationGetResults = 8 // IAsyncOperation<T>

	slotAsyncInfoStatus    = 7 // IAsyncInfo
	slotAsyncInfoErrorCode = 8

	slotVectorGetAt = 6 // IVectorView<T>
	slotVectorSize  = 7
)

// GlobalSystemMediaTransportControlsSessionPlaybackStatus.
const (
	statusPlaying int32 = 4
	statusPaused  int32 = 5
)

// AsyncStatus.
const (
	asyncStarted   int32 = 0
	asyncCompleted int32 = 1
	asyncCanceled  int32 = 2
)

const roInitMultithreaded = 1

var (
	combase                       = windows.NewLazySystemDLL("combase.dll")
	procRoInitialize              = combase.NewProc("RoInitialize")
	procRoUninitialize            = combase.NewProc("RoUninitialize")
	procRoGetActivationFactory    = combase.NewProc("RoGetActivationFactory")
	procWindowsCreateString       = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString       = combase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuffer = combase.NewProc("WindowsGetStringRawBuffer")
)

// checkHRESULT reads only the low 32 bits: the rest of the register is undefined.
// S_FALSE is a success.
func checkHRESULT(name string, r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("%s: HRESULT 0x%08X: %w", name, uint32(r), windows.Errno(uint32(r)))
	}
	return nil
}

// loadCombase turns a missing entry point into an error, where Call would panic.
func loadCombase() error {
	for _, proc := range []*windows.LazyProc{
		procRoInitialize, procRoUninitialize, procRoGetActivationFactory,
		procWindowsCreateString, procWindowsDeleteString, procWindowsGetStringRawBuffer,
	} {
		if err := proc.Find(); err != nil {
			return err
		}
	}
	return nil
}

// object is a COM interface pointer. The memory belongs to COM, not to Go.
type object struct {
	vtable *[20]uintptr // longer than any slot used here
}

// get calls a method whose only parameter is an out pointer.
func (o *object) get(name string, slot int, out unsafe.Pointer) error {
	r, _, _ := syscall.SyscallN(o.vtable[slot], uintptr(unsafe.Pointer(o)), uintptr(out))
	return checkHRESULT(name, r)
}

// getObject is get for methods returning an interface; WinRT may return null.
func (o *object) getObject(name string, slot int) (*object, error) {
	var out *object
	if err := o.get(name, slot, unsafe.Pointer(&out)); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("%s returned nothing", name)
	}
	return out, nil
}

func (o *object) queryInterface(iid *windows.GUID) (*object, error) {
	var out *object
	r, _, _ := syscall.SyscallN(o.vtable[slotQueryInterface], uintptr(unsafe.Pointer(o)),
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if err := checkHRESULT("QueryInterface", r); err != nil {
		return nil, err
	}
	return out, nil
}

func (o *object) release() {
	_, _, _ = syscall.SyscallN(o.vtable[slotRelease], uintptr(unsafe.Pointer(o)))
}

// at returns one element of an IVectorView of interfaces.
func (o *object) at(index uint32) (*object, error) {
	var out *object
	r, _, _ := syscall.SyscallN(o.vtable[slotVectorGetAt], uintptr(unsafe.Pointer(o)),
		uintptr(index), uintptr(unsafe.Pointer(&out)))
	if err := checkHRESULT("IVectorView.GetAt", r); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("IVectorView.GetAt(%d) returned nothing", index)
	}
	return out, nil
}

// hstring is an opaque HSTRING handle; null is the empty string.
type hstring unsafe.Pointer

func newHString(s string) (hstring, error) {
	text, err := windows.UTF16FromString(s)
	if err != nil {
		return nil, err
	}
	var h hstring
	r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&text[0])),
		uintptr(len(text)-1), uintptr(unsafe.Pointer(&h)))
	return h, checkHRESULT("WindowsCreateString", r)
}

func deleteHString(h hstring) {
	_, _, _ = procWindowsDeleteString.Call(uintptr(h))
}

// getString reads a string property.
func (o *object) getString(name string, slot int) (string, error) {
	var h hstring
	if err := o.get(name, slot, unsafe.Pointer(&h)); err != nil {
		return "", err
	}
	defer deleteHString(h)
	var length uint32
	r, _, _ := procWindowsGetStringRawBuffer.Call(uintptr(h), uintptr(unsafe.Pointer(&length)))
	if length == 0 {
		return "", nil
	}
	// The buffer belongs to h. Reading the pointer through &r avoids an
	// integer-to-pointer conversion, which vet rejects; it is not Go memory.
	buffer := *(**uint16)(unsafe.Pointer(&r))
	return windows.UTF16ToString(unsafe.Slice(buffer, length)), nil
}

func activationFactory(class string, iid *windows.GUID) (*object, error) {
	name, err := newHString(class)
	if err != nil {
		return nil, err
	}
	defer deleteHString(name)
	var factory *object
	r, _, _ := procRoGetActivationFactory.Call(uintptr(name),
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&factory)))
	if err := checkHRESULT("RoGetActivationFactory", r); err != nil {
		return nil, err
	}
	return factory, nil
}
