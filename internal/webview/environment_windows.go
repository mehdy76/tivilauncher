package webview

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// installedKey is where the installer of the WebView2 Runtime tells its folder.
const installedKey = `SOFTWARE\Microsoft\EdgeUpdate\ClientState\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

// compatible is the version of WebView2 whose interfaces are used here.
const compatible = "128.0.2739.15"

// runtimeDLL returns the library that the loader of Microsoft would find.
func runtimeDLL() (string, error) {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		key, err := registry.OpenKey(root, installedKey, registry.QUERY_VALUE|registry.WOW64_32KEY)
		if err != nil {
			continue
		}
		folder, _, err := key.GetStringValue("EBWebView")
		_ = key.Close()
		if err == nil && filepath.IsAbs(folder) {
			arch := map[string]string{"amd64": "x64", "arm64": "arm64", "386": "x86"}[runtime.GOARCH]
			return filepath.Join(folder, "EBWebView", arch, "EmbeddedBrowserWebView.dll"), nil
		}
	}
	return "", errors.New("the WebView2 Runtime is not installed")
}

// options is the COM object that holds the settings of an environment.
type options struct {
	table               *[11]uintptr
	arguments, language string
	extensions          *extensionOptions // nil without extensions
}

// extensionOptions is the part of the options that lets extensions run.
type extensionOptions struct {
	table *[5]uintptr
	of    *options
}

var extensionTable = sync.OnceValue(func() *[5]uintptr {
	one := windows.NewCallback(func(*extensionOptions) uintptr { return 1 })
	return &[5]uintptr{
		windows.NewCallback(func(e *extensionOptions, iid *windows.GUID, out *unsafe.Pointer) uintptr {
			return e.of.query(iid, out)
		}), one, one,
		windows.NewCallback(func(_ *extensionOptions, out *int32) uintptr {
			*out = 1
			return 0
		}),
		windows.NewCallback(func(*extensionOptions, uintptr) uintptr { return 0 }),
	}
})

func (o *options) query(iid *windows.GUID, out *unsafe.Pointer) uintptr {
	switch {
	case *iid == iidUnknown, *iid == iidOptions:
		*out = unsafe.Pointer(o)
	case *iid == iidExtensionOptions && o.extensions != nil:
		*out = unsafe.Pointer(o.extensions)
	default:
		*out = nil
		return uintptr(windows.E_NOINTERFACE)
	}
	return 0
}

var optionsTable = sync.OnceValue(func() *[11]uintptr {
	give := func(value func(o *options) string) uintptr {
		return windows.NewCallback(func(o *options, out *unsafe.Pointer) uintptr {
			*out = allocated(value(o))
			return 0
		})
	}
	ignore := windows.NewCallback(func(*options, uintptr) uintptr { return 0 })
	one := windows.NewCallback(func(*options) uintptr { return 1 }) // it lives longer than its use
	return &[11]uintptr{
		windows.NewCallback(func(o *options, iid *windows.GUID, out *unsafe.Pointer) uintptr {
			return o.query(iid, out)
		}), one, one,
		give(func(o *options) string { return o.arguments }), ignore,
		give(func(o *options) string { return o.language }), ignore,
		give(func(*options) string { return compatible }), ignore,
		windows.NewCallback(func(_ *options, out *int32) uintptr { // no account of Windows
			*out = 0
			return 0
		}), ignore,
	}
})

// allocated copies a string where WebView2 frees it.
func allocated(text string) unsafe.Pointer {
	wide, err := windows.UTF16FromString(text)
	if err != nil {
		wide = []uint16{0}
	}
	memory, _, _ := procCoTaskMemAlloc.Call(uintptr(len(wide) * 2))
	pointer := *(*unsafe.Pointer)(unsafe.Pointer(&memory))
	if pointer != nil {
		copy(unsafe.Slice((*uint16)(pointer), len(wide)), wide)
	}
	return pointer
}

// kept are the options in use, for the collector to leave them.
var kept []*options

// environment starts the browser of a data folder. done gets it to keep.
func environment(dataDir, arguments, language string, extensions bool, done func(*object, error)) error {
	path, err := runtimeDLL()
	if err != nil {
		return err
	}
	// Its own folder holds what it needs.
	library, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	create, err := windows.GetProcAddress(library, "CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		return err
	}
	folder, err := windows.UTF16PtrFromString(dataDir)
	if err != nil {
		return err
	}
	o := &options{table: optionsTable(), arguments: arguments, language: language}
	if extensions {
		o.extensions = &extensionOptions{table: extensionTable(), of: o}
	}
	kept = append(kept, o)
	return with(func(result uintptr, created unsafe.Pointer) {
		if err := check(result); err != nil || created == nil {
			done(nil, errors.Join(errors.New("the browser does not start"), err))
			return
		}
		done((*object)(created).as(&iidEnvironment))
	}, func(h uintptr) error {
		const checkRunning, installed = 1, 0
		return check(invoke(create, checkRunning, installed, uintptr(unsafe.Pointer(folder)), uintptr(unsafe.Pointer(o)), h))
	})
}
