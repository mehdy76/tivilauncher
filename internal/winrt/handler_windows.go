package winrt

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iidUnknown = windows.GUID{Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	// Can be called from any thread.
	iidAgile = windows.GUID{Data1: 0x94ea2b94, Data2: 0xe9cc, Data3: 0x49e0, Data4: [8]byte{0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}}
)

const (
	resultNoInterface = 0x80004002
	resultPointer     = 0x80004003
)

// Handler is a TypedEventHandler written in Go, for Windows to call.
type Handler struct {
	vtable *[4]uintptr // first: Windows reads it
	refs   atomic.Int32
	iid    windows.GUID
	invoke func(sender, arguments *Object)
}

// handlers keeps those that Windows still holds, which the garbage collector cannot see.
var handlers sync.Map

// One table for all of them: Go never frees what NewCallback gives.
var handlerTable = sync.OnceValue(func() *[4]uintptr {
	return &[4]uintptr{
		syscall.NewCallback(func(h *Handler, iid *windows.GUID, out *uintptr) uintptr {
			if out == nil {
				return resultPointer
			}
			if *iid != iidUnknown && *iid != iidAgile && *iid != h.iid {
				*out = 0
				return resultNoInterface
			}
			h.refs.Add(1)
			*out = uintptr(unsafe.Pointer(h))
			return 0
		}),
		syscall.NewCallback(func(h *Handler) uintptr { return uintptr(h.refs.Add(1)) }),
		syscall.NewCallback(func(h *Handler) uintptr { return uintptr(h.drop()) }),
		syscall.NewCallback(func(h *Handler, sender, arguments *Object) uintptr {
			h.invoke(sender, arguments)
			return 0
		}),
	}
})

func (h *Handler) drop() int32 {
	left := h.refs.Add(-1)
	if left == 0 {
		handlers.Delete(h)
	}
	return left
}

// NewHandler makes one for the event whose handlers have this IID. Windows calls invoke
// from threads of its own, with objects that are only valid during the call: AddRef keeps
// one longer. Close gives up the reference of the caller.
func NewHandler(iid windows.GUID, invoke func(sender, arguments *Object)) *Handler {
	h := &Handler{vtable: handlerTable(), iid: iid, invoke: invoke}
	h.refs.Store(1)
	handlers.Store(h, struct{}{})
	return h
}

// Close leaves the handler to those who still use it.
func (h *Handler) Close() { h.drop() }

// Subscribe registers a handler with the add method of an event, whose remove method is
// the next one. The function returned removes it.
func (o *Object) Subscribe(name string, slot int, iid windows.GUID, invoke func(sender, arguments *Object)) (func(), error) {
	h := NewHandler(iid, invoke)
	defer h.Close() // the event has its own reference
	var token int64
	if err := o.Call(name, slot, uintptr(unsafe.Pointer(h)), uintptr(unsafe.Pointer(&token))); err != nil {
		return nil, err
	}
	return func() { _ = o.Call(name, slot+1, uintptr(token)) }, nil
}
