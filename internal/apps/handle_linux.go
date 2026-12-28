package apps

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// gtk are the functions of the GTK that the program has loaded, 0 for those it lacks.
var gtk = sync.OnceValue(func() (f struct{ surface4, xid4, window3, xid3 uintptr }) {
	find := func(name string) uintptr {
		address, err := purego.Dlsym(purego.RTLD_DEFAULT, name)
		if err != nil {
			return 0
		}
		return address
	}
	f.surface4, f.xid4 = find("gtk_native_get_surface"), find("gdk_x11_surface_get_xid")
	f.window3, f.xid3 = find("gtk_widget_get_window"), find("gdk_x11_window_get_xid")
	return f
})

// Handle turns what Wails gives as the native window, a GtkWindow, into what this
// package takes: the window of X. It is 0 until GTK has made it, just before it shows.
func Handle(native unsafe.Pointer) uintptr {
	if native == nil {
		return 0
	}
	f := gtk()
	inner, xid := f.surface4, f.xid4 // GTK 4
	if inner == 0 || xid == 0 {
		inner, xid = f.window3, f.xid3 // GTK 3
	}
	if inner == 0 || xid == 0 {
		return 0
	}
	surface, _, _ := purego.SyscallN(inner, uintptr(native))
	if surface == 0 {
		return 0
	}
	handle, _, _ := purego.SyscallN(xid, surface)
	return handle
}
