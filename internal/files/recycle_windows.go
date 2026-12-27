package files

import (
	"errors"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	classFileOperation = windows.GUID{Data1: 0x3ad05575, Data2: 0x8857, Data3: 0x4850, Data4: [8]byte{0x92, 0x77, 0x11, 0xb8, 0x5b, 0xdb, 0x8e, 0x09}}
	iidFileOperation   = windows.GUID{Data1: 0x947aab5f, Data2: 0x0a5c, Data3: 0x4c13, Data4: [8]byte{0xb4, 0xd6, 0x4b, 0xf7, 0x83, 0x6f, 0xc9, 0xf8}}
	iidShellItem       = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}

	procCoCreateInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	procCreateItem       = windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")
)

// Slots of IFileOperation.
const (
	slotRelease = 2
	slotFlags   = 5
	slotDelete  = 18
	slotPerform = 21
)

const (
	// Without a window or a question, and to the recycle bin.
	recycleFlags = 0x4 | 0x10 | 0x40 | 0x400 | 0x2000 | 0x80000 | 0x100000
	// willRecycle is among the flags of PreDeleteItem, else the file would be lost.
	willRecycle = 0x80
	abort       = 0x80004004
)

type object struct{ table *[22]uintptr }

func (o *object) call(slot int, args ...uintptr) error {
	result, _, _ := syscall.SyscallN(o.table[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(result) < 0 {
		return syscall.Errno(uint32(result))
	}
	return nil
}

// witness is an IFileOperationProgressSink. It stops Windows from deleting for good
// what the recycle bin of the disk does not take.
type witness struct {
	table *[19]uintptr
	// lost: something would have been. It is not deleted.
	lost bool
}

// witnessTable is shared: windows.NewCallback never frees its callbacks.
var witnessTable = sync.OnceValue(func() *[19]uintptr {
	var table [19]uintptr
	// The witness lives longer than its use: counting is of no use.
	ignore := windows.NewCallback(func(*witness) uintptr { return 0 })
	for i := range table {
		table[i] = ignore
	}
	table[0] = windows.NewCallback(func(w *witness, _ uintptr, out **witness) uintptr {
		*out = w
		return 0
	})
	one := windows.NewCallback(func(*witness) uintptr { return 1 })
	table[1], table[2] = one, one
	table[11] = windows.NewCallback(func(w *witness, flags uintptr) uintptr {
		if flags&willRecycle == 0 {
			w.lost = true
			return abort
		}
		return 0
	})
	return &table
})

// recycle moves a file or a folder to the recycle bin. With lost, there is none for it,
// and it is still there.
func (windowsSystem) recycle(path string) (lost bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err != nil && !errors.Is(err, syscall.Errno(1)) {
		return false, err
	}
	defer windows.CoUninitialize()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false, err
	}
	var operation, item *object
	if result, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&classFileOperation)), 0, windows.CLSCTX_INPROC_SERVER,
		uintptr(unsafe.Pointer(&iidFileOperation)), uintptr(unsafe.Pointer(&operation))); int32(result) < 0 {
		return false, syscall.Errno(uint32(result))
	}
	defer func() { _ = operation.call(slotRelease) }()
	if result, _, _ := procCreateItem.Call(uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&item))); int32(result) < 0 {
		return false, syscall.Errno(uint32(result))
	}
	defer func() { _ = item.call(slotRelease) }()

	w := &witness{table: witnessTable()}
	var pin runtime.Pinner
	pin.Pin(w)
	defer pin.Unpin()
	if err := operation.call(slotFlags, recycleFlags); err != nil {
		return false, err
	}
	if err := operation.call(slotDelete, uintptr(unsafe.Pointer(item)), uintptr(unsafe.Pointer(w))); err != nil {
		return false, err
	}
	err = operation.call(slotPerform)
	return w.lost, err
}

// erase deletes the links that are in a folder, not what they lead to.
func (windowsSystem) erase(path string) error { return os.RemoveAll(path) }
