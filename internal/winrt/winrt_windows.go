// Package winrt calls the Windows Runtime by hand: its objects are COM interfaces,
// whose methods are known by their place in a table.
package winrt

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Method order and enum values of this package were read on Windows 11 build 26300
// from C:\Windows\System32\WinMetadata\Windows.Foundation.winmd, by .NET reflection in
// Windows PowerShell 5.1. Methods sorted by metadata token are in vtable order.
var iidAsyncInfo = windows.GUID{Data1: 0x00000036, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}

// Vtable slots. IUnknown takes 0-2 and IInspectable 3-5.
const (
	slotQueryInterface = 0
	slotAddRef         = 1
	slotRelease        = 2

	slotOperationGetResults = 8 // IAsyncOperation<T>

	slotAsyncInfoStatus    = 7 // IAsyncInfo
	slotAsyncInfoErrorCode = 8
	slotAsyncInfoCancel    = 9

	slotVectorGetAt = 6 // IVectorView<T>
	slotVectorSize  = 7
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
	procCoIncrementMTAUsage       = combase.NewProc("CoIncrementMTAUsage")
	procRoGetActivationFactory    = combase.NewProc("RoGetActivationFactory")
	procRoActivateInstance        = combase.NewProc("RoActivateInstance")
	procWindowsCreateString       = combase.NewProc("WindowsCreateString")
	procWindowsDeleteString       = combase.NewProc("WindowsDeleteString")
	procWindowsGetStringRawBuffer = combase.NewProc("WindowsGetStringRawBuffer")
)

// Check reads only the low 32 bits: the rest of the register is undefined.
// S_FALSE is a success.
func Check(name string, r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("%s: HRESULT 0x%08X: %w", name, uint32(r), windows.Errno(uint32(r)))
	}
	return nil
}

// Load turns a missing entry point into an error, where Call would panic.
func Load() error {
	for _, proc := range []*windows.LazyProc{
		procRoInitialize, procRoUninitialize, procRoGetActivationFactory, procRoActivateInstance,
		procWindowsCreateString, procWindowsDeleteString, procWindowsGetStringRawBuffer,
	} {
		if err := proc.Find(); err != nil {
			return err
		}
	}
	return nil
}

// Object is a COM interface pointer. The memory belongs to COM, not to Go.
type Object struct {
	vtable *[64]uintptr // longer than any slot used here
}

// Call calls a method. A pointer to Go memory must be converted in the call itself.
//
//go:uintptrescapes
func (o *Object) Call(name string, slot int, arguments ...uintptr) error {
	r, _, _ := syscall.SyscallN(o.vtable[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, arguments...)...)
	return Check(name, r)
}

// AddRef keeps the object until one more Release.
func (o *Object) AddRef() {
	_, _, _ = syscall.SyscallN(o.vtable[slotAddRef], uintptr(unsafe.Pointer(o)))
}

// Get calls a method whose only parameter is an out pointer.
func (o *Object) Get(name string, slot int, out unsafe.Pointer) error {
	r, _, _ := syscall.SyscallN(o.vtable[slot], uintptr(unsafe.Pointer(o)), uintptr(out))
	return Check(name, r)
}

// GetObject is Get for methods returning an interface; WinRT may return null.
func (o *Object) GetObject(name string, slot int) (*Object, error) {
	var out *Object
	if err := o.Get(name, slot, unsafe.Pointer(&out)); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("%s returned nothing", name)
	}
	return out, nil
}

func (o *Object) QueryInterface(iid *windows.GUID) (*Object, error) {
	var out *Object
	r, _, _ := syscall.SyscallN(o.vtable[slotQueryInterface], uintptr(unsafe.Pointer(o)),
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if err := Check("QueryInterface", r); err != nil {
		return nil, err
	}
	return out, nil
}

func (o *Object) Release() {
	_, _, _ = syscall.SyscallN(o.vtable[slotRelease], uintptr(unsafe.Pointer(o)))
}

// At returns one element of an IVectorView of interfaces.
func (o *Object) At(index uint32) (*Object, error) {
	var out *Object
	r, _, _ := syscall.SyscallN(o.vtable[slotVectorGetAt], uintptr(unsafe.Pointer(o)),
		uintptr(index), uintptr(unsafe.Pointer(&out)))
	if err := Check("IVectorView.GetAt", r); err != nil {
		return nil, err
	}
	if out == nil {
		return nil, fmt.Errorf("IVectorView.GetAt(%d) returned nothing", index)
	}
	return out, nil
}

// Each calls f for the elements of an IVectorView of interfaces, which are only valid
// during the call.
func (o *Object) Each(f func(element *Object) error) error {
	var size uint32
	if err := o.Get("IVectorView.get_Size", slotVectorSize, unsafe.Pointer(&size)); err != nil {
		return err
	}
	for i := range size {
		element, err := o.At(i)
		if err != nil {
			return err
		}
		err = f(element)
		element.Release()
		if err != nil {
			return err
		}
	}
	return nil
}

// HString is an opaque HSTRING handle; null is the empty string.
type HString unsafe.Pointer

func NewString(s string) (HString, error) {
	text, err := windows.UTF16FromString(s)
	if err != nil {
		return nil, err
	}
	var h HString
	r, _, _ := procWindowsCreateString.Call(uintptr(unsafe.Pointer(&text[0])),
		uintptr(len(text)-1), uintptr(unsafe.Pointer(&h)))
	return h, Check("WindowsCreateString", r)
}

func DeleteString(h HString) {
	_, _, _ = procWindowsDeleteString.Call(uintptr(h))
}

// GetString reads a string property.
func (o *Object) GetString(name string, slot int) (string, error) {
	var h HString
	if err := o.Get(name, slot, unsafe.Pointer(&h)); err != nil {
		return "", err
	}
	defer DeleteString(h)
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

func Factory(class string, iid *windows.GUID) (*Object, error) {
	name, err := NewString(class)
	if err != nil {
		return nil, err
	}
	defer DeleteString(name)
	var factory *Object
	r, _, _ := procRoGetActivationFactory.Call(uintptr(name),
		uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&factory)))
	if err := Check("RoGetActivationFactory", r); err != nil {
		return nil, err
	}
	return factory, nil
}

// Activate makes an object of a class that needs nothing to start with, and returns one
// of its interfaces.
func Activate(class string, iid *windows.GUID) (*Object, error) {
	name, err := NewString(class)
	if err != nil {
		return nil, err
	}
	defer DeleteString(name)
	var object *Object
	r, _, _ := procRoActivateInstance.Call(uintptr(name), uintptr(unsafe.Pointer(&object)))
	if err := Check("RoActivateInstance", r); err != nil {
		return nil, err
	}
	defer object.Release()
	return object.QueryInterface(iid)
}

// SetString writes a string property.
func (o *Object) SetString(name string, slot int, value string) error {
	h, err := NewString(value)
	if err != nil {
		return err
	}
	defer DeleteString(h)
	return o.Call(name, slot, uintptr(h))
}
