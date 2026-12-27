package stats

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The names and sizes of the graphics cards are only given by DXGI.
var (
	procCreateFactory = windows.NewLazySystemDLL("dxgi.dll").NewProc("CreateDXGIFactory1")
	iidFactory1       = windows.GUID{Data1: 0x770AAE78, Data2: 0xF26F, Data3: 0x4DBA, Data4: [8]byte{0xA8, 0x29, 0x25, 0x3C, 0x83, 0xD1, 0xB3, 0x87}}
)

// Vtable slots, from dxgi.h.
const (
	slotRelease       = 2
	slotEnumAdapters1 = 12 // IDXGIFactory1
	slotGetDesc1      = 10 // IDXGIAdapter1

	adapterSoftware = 2
)

// comObject is a pointer to a table of methods.
type comObject struct{ vtable *[16]uintptr }

func (o *comObject) release() {
	_, _, _ = syscall.SyscallN(o.vtable[slotRelease], uintptr(unsafe.Pointer(o)))
}

// adapterDesc is DXGI_ADAPTER_DESC1.
type adapterDesc struct {
	description                     [128]uint16
	vendor, device, subsystem, rev  uint32
	dedicatedVideo, dedicatedSystem uintptr
	sharedSystem                    uintptr
	luidLow                         uint32
	luidHigh                        int32
	flags                           uint32
}

type adapter struct {
	id, name          string
	dedicated, shared uint64
}

// adapters lists the graphics cards, the one of the main screen first.
func adapters() []adapter {
	if procCreateFactory.Find() != nil {
		return nil
	}
	var factory *comObject
	if r, _, _ := procCreateFactory.Call(uintptr(unsafe.Pointer(&iidFactory1)), uintptr(unsafe.Pointer(&factory))); int32(r) < 0 {
		return nil
	}
	defer factory.release()
	var found []adapter
	for i := range 8 {
		var card *comObject
		if r, _, _ := syscall.SyscallN(factory.vtable[slotEnumAdapters1], uintptr(unsafe.Pointer(factory)), uintptr(i), uintptr(unsafe.Pointer(&card))); int32(r) < 0 {
			break
		}
		var desc adapterDesc
		r, _, _ := syscall.SyscallN(card.vtable[slotGetDesc1], uintptr(unsafe.Pointer(card)), uintptr(unsafe.Pointer(&desc)))
		card.release()
		if int32(r) < 0 || desc.flags&adapterSoftware != 0 {
			continue
		}
		found = append(found, adapter{
			id:        fmt.Sprintf("luid_0x%08x_0x%08x", uint32(desc.luidHigh), desc.luidLow),
			name:      windows.UTF16ToString(desc.description[:]),
			dedicated: uint64(desc.dedicatedVideo),
			shared:    uint64(desc.sharedSystem),
		})
	}
	return found
}
