// Package webview shows a page of the web in a window, with WebView2. Wails does it
// too, but its window lets the page speak to Go: this one gives pages nothing to call.
// Except for Open, everything runs on the thread of the window, events included.
package webview

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ole32              = windows.NewLazySystemDLL("ole32.dll")
	procCoTaskMemAlloc = ole32.NewProc("CoTaskMemAlloc")
	iidUnknown         = windows.GUID{Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidEnvironment     = windows.GUID{Data1: 0xB96D755E, Data2: 0x0319, Data3: 0x4E92, Data4: [8]byte{0xA2, 0x96, 0x23, 0x43, 0x6F, 0x46, 0xA1, 0xFC}}
	// iidEnvironmentMade is the only handler whose identity WebView2 asks.
	iidEnvironmentMade  = windows.GUID{Data1: 0x4E8A3389, Data2: 0xC9D8, Data3: 0x4BD2, Data4: [8]byte{0xB6, 0xB5, 0x12, 0x4F, 0xEE, 0x6C, 0xC1, 0x4D}}
	iidOptions          = windows.GUID{Data1: 0x2FDE08A8, Data2: 0x1E9A, Data3: 0x4766, Data4: [8]byte{0x8C, 0x05, 0x95, 0xA9, 0xCE, 0xB9, 0xD1, 0xC5}}
	iidExtensionOptions = windows.GUID{Data1: 0x57D29CC3, Data2: 0xC84F, Data3: 0x42A0, Data4: [8]byte{0xB0, 0xE2, 0xEF, 0xFB, 0xD5, 0xE1, 0x79, 0xDE}}
	iidProfile7         = windows.GUID{Data1: 0x7B4C7906, Data2: 0xA1AA, Data3: 0x4CB4, Data4: [8]byte{0xB7, 0x23, 0xDB, 0x09, 0xF8, 0x13, 0xD5, 0x41}}
	iidWebView22        = windows.GUID{Data1: 0xDB75DFC7, Data2: 0xA857, Data3: 0x4632, Data4: [8]byte{0xA3, 0x98, 0x69, 0x69, 0xDD, 0xE2, 0x6C, 0x0A}}
	iidController4      = windows.GUID{Data1: 0x97D418D5, Data2: 0xA426, Data3: 0x4E49, Data4: [8]byte{0xA1, 0x51, 0xE1, 0xA1, 0x0F, 0x32, 0x7D, 0x9E}}
	iidSettings8        = windows.GUID{Data1: 0x9E6B0E8F, Data2: 0x86AD, Data3: 0x4E81, Data4: [8]byte{0x81, 0x47, 0xA9, 0xB5, 0xED, 0xB6, 0x86, 0x50}}
	iidDevToolsEvent2   = windows.GUID{Data1: 0x2DC4959D, Data2: 0x1494, Data3: 0x4393, Data4: [8]byte{0x95, 0xBA, 0xBE, 0xA4, 0xCB, 0x9E, 0xBD, 0x1B}}
	iidPermissionEvent3 = windows.GUID{Data1: 0xE61670BC, Data2: 0x3DCE, Data3: 0x4177, Data4: [8]byte{0x86, 0xD2, 0xC6, 0x29, 0xAE, 0x3C, 0xB6, 0xAC}}
)

// Slots of IUnknown.
const (
	slotQueryInterface = 0
	slotAddRef         = 1
	slotRelease        = 2
)

// object is a COM object of WebView2: a pointer to its table of methods.
type object struct{ table *[128]uintptr }

// The directive keeps the variables whose addresses are in args in place.
//
//go:uintptrescapes
func (o *object) call(slot int, args ...uintptr) error {
	result, _, _ := syscall.SyscallN(o.table[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return check(result)
}

func check(result uintptr) error {
	if int32(uint32(result)) < 0 {
		code := uint32(result)
		if code>>16 == 0x8007 { // an error of Windows
			code &= 0xFFFF
		}
		return fmt.Errorf("WebView2: %w", syscall.Errno(code))
	}
	return nil
}

func (o *object) as(iid *windows.GUID) (out *object, err error) {
	err = o.call(slotQueryInterface, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	return out, err
}

func (o *object) release() {
	_, _, _ = syscall.SyscallN(o.table[slotRelease], uintptr(unsafe.Pointer(o)))
}

func (o *object) object(slot int) (out *object, err error) {
	err = o.call(slot, uintptr(unsafe.Pointer(&out)))
	return out, err
}

// text reads a property that is a string, empty when it cannot.
func (o *object) text(slot int) string {
	var value *uint16
	if err := o.call(slot, uintptr(unsafe.Pointer(&value))); err != nil || value == nil {
		return ""
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(value))
	return windows.UTF16PtrToString(value)
}

// number reads a property that is a BOOL or an enumeration, 0 when it cannot.
func (o *object) number(slot int) int32 {
	var value int32
	if o.call(slot, uintptr(unsafe.Pointer(&value))) != nil {
		return 0
	}
	return value
}

func (o *object) set(slot int, on bool) error {
	var value uintptr
	if on {
		value = 1
	}
	return o.call(slot, value)
}

func (o *object) setText(slot int, value string) error {
	wide, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return err
	}
	return o.call(slot, uintptr(unsafe.Pointer(wide)))
}

// handler is a COM object that WebView2 calls. All its handlers have the same shape:
// what happened, or who tells, then the details.
type handler struct {
	table  *[4]uintptr
	refs   int32
	invoke func(first uintptr, args unsafe.Pointer)
}

var (
	handlersMu sync.Mutex
	// handlers keeps those that WebView2 holds: it is not seen by the collector.
	handlers = make(map[*handler]bool)

	handlerTable = sync.OnceValue(func() *[4]uintptr {
		return &[4]uintptr{
			windows.NewCallback(func(h *handler, iid *windows.GUID, out *unsafe.Pointer) uintptr {
				if *iid != iidUnknown && *iid != iidEnvironmentMade {
					*out = nil
					return uintptr(windows.E_NOINTERFACE)
				}
				h.count(1)
				*out = unsafe.Pointer(h)
				return 0
			}),
			windows.NewCallback(func(h *handler) uintptr { return h.count(1) }),
			windows.NewCallback(func(h *handler) uintptr { return h.count(-1) }),
			windows.NewCallback(func(h *handler, first uintptr, args unsafe.Pointer) uintptr {
				h.invoke(first, args)
				return 0
			}),
		}
	})
)

func (h *handler) count(by int32) uintptr {
	handlersMu.Lock()
	defer handlersMu.Unlock()
	h.refs += by
	if h.refs <= 0 {
		delete(handlers, h)
	}
	return uintptr(h.refs)
}

// with gives a new handler to use, which then lives as long as WebView2 needs it.
func with(invoke func(first uintptr, args unsafe.Pointer), use func(h uintptr) error) error {
	h := &handler{table: handlerTable(), refs: 1, invoke: invoke}
	handlersMu.Lock()
	handlers[h] = true
	handlersMu.Unlock()
	defer h.count(-1)
	return use(uintptr(unsafe.Pointer(h)))
}

// on listens to an event until the end.
func (o *object) on(slot int, event func(args *object)) error {
	return with(func(_ uintptr, args unsafe.Pointer) { event((*object)(args)) }, func(h uintptr) error {
		var token int64
		return o.call(slot, h, uintptr(unsafe.Pointer(&token)))
	})
}
