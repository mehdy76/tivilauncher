package main

import (
	"net/http"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/webview"
)

// pages are those of the window over the site.
func pages(d *driver) http.Handler { return d.overlay }

// fill says what the window holds. No page of Wails: it would let the site speak to Go.
func (s *screen) fill(options *application.WebviewWindowOptions) {
	options.NativeContent = &application.NativeContentOptions{
		Attach: func(host *application.WebviewWindow) error {
			handle := apps.Handle(host.NativeWindow())
			if err := listen(handle, s); err != nil {
				return err
			}
			return s.attach(handle)
		},
		Close: func(done func()) {
			s.detach()
			done()
		},
	}
}

// follow has nothing more to do once the window is made.
func (s *screen) follow() {}

// keepKeyboard has nothing to do: the menus never take it.
func (s *screen) keepKeyboard() {}

// onThread runs what the page tells. It does so on the thread of the window already.
func onThread(f func()) { f() }

// chromium are more options of the browser.
func chromium(uintptr) string { return "" }

func giveKeyboard(window uintptr) { _, _, _ = procSetFocus.Call(window) }

// inside is the rectangle of a window that a page can fill.
func inside(window uintptr) (r webview.Rect) {
	_, _, _ = procGetClientRect.Call(window, uintptr(unsafe.Pointer(&r)))
	return r
}
