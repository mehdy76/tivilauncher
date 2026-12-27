package webview

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Slots of the interfaces of extensions, from WebView2.h.
const (
	slotAddExtension  = 22 // ICoreWebView2Profile7
	slotGetExtensions = 23

	slotCount = 3 // ICoreWebView2BrowserExtensionList
	slotAt    = 4

	slotID     = 3 // ICoreWebView2BrowserExtension
	slotRemove = 5
)

// Extend runs the extension of a folder, which holds its manifest.json, in all the pages
// that open from then on, and removes the others: the data folder keeps those of the
// last times. done comes once, and pages work whatever it says.
func (v *View) Extend(folder string, done func(error)) {
	profile, err := v.profile()
	if err != nil {
		done(errors.Join(errors.New("no extension in this WebView2 Runtime"), err))
		return
	}
	finish := func(err error) {
		profile.release()
		done(err)
	}
	path, err := windows.UTF16PtrFromString(folder)
	if err != nil {
		finish(err)
		return
	}
	// Adding it again is how one that has changed is read again.
	err = with(func(result uintptr, added unsafe.Pointer) {
		if err := check(result); err != nil || added == nil {
			// One of another folder must not run in its place.
			finish(errors.Join(errors.New("the extension does not start"), err, v.keepOnly(profile, "")))
			return
		}
		finish(v.keepOnly(profile, (*object)(added).text(slotID)))
	}, func(h uintptr) error {
		return profile.call(slotAddExtension, uintptr(unsafe.Pointer(path)), h)
	})
	if err != nil {
		finish(err)
	}
}

func (v *View) profile() (*object, error) {
	basic, err := v.web.object(slotProfile)
	if err != nil {
		return nil, err
	}
	defer basic.release()
	return basic.as(&iidProfile7)
}

// keepOnly removes the extensions other than the one that has this identifier, without
// waiting.
func (v *View) keepOnly(profile *object, id string) error {
	return with(func(result uintptr, found unsafe.Pointer) {
		if check(result) != nil || found == nil {
			return
		}
		list := (*object)(found)
		for i := range list.number(slotCount) {
			var extension *object
			if list.call(slotAt, uintptr(i), uintptr(unsafe.Pointer(&extension))) != nil {
				continue
			}
			if extension.text(slotID) != id {
				_ = with(func(uintptr, unsafe.Pointer) {}, func(h uintptr) error { return extension.call(slotRemove, h) })
			}
			extension.release()
		}
	}, func(h uintptr) error { return profile.call(slotGetExtensions, h) })
}
