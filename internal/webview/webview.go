// Package webview shows pages of the web in a window of ours, and drives them. Windows does
// it with WebView2, Linux with Chrome or Chromium, a program of its own. Both speak the
// DevTools protocol. Wails shows pages too, but they can speak to Go: this package gives
// them nothing to call.
//
// On Windows, except for Open, everything belongs to the thread of the window. On Linux, View can be used
// from anywhere, and what it calls comes from one goroutine of its own, one call after the
// other: it must not wait there for an answer of the View.
package webview

// maxIcon is the largest image of a site, in bytes.
const maxIcon = 1 << 18

// Rect is a rectangle of a window, in pixels. It is laid out as the RECT of Windows.
type Rect struct{ Left, Top, Right, Bottom int32 }

// Events are what a page does. Those left nil are ignored. What a page could ask of the
// PC, permissions, downloads, passwords of servers and other programs, is always
// refused, and so is a server whose certificate is wrong.
type Events struct {
	// Starting tells whether an address may show, in the page itself or in a frame.
	Starting func(address string, frame bool) bool
	// Completed tells why nothing shows, or StatusOK.
	Completed func(status Status)
	// Changed is any of the address, the title and the history.
	Changed   func()
	NewWindow func(address string)
	// Request tells whether to block a request.
	Request func(address string) bool
	// Dialog is a question of the page, which waits for the answer.
	Dialog     func(kind DialogKind, message, value string, answer func(ok bool, value string))
	FullScreen func(on bool)
	Download   func()
	// Crashed is a page that shows no more. gone means that the browser itself ended.
	Crashed func(gone bool)
	Menu    func()
	Focused func() // the page took the keyboard
	Close   func()
}

// Options say where a page shows.
type Options struct {
	Window    uintptr
	DataDir   string
	Arguments string // of Chromium, as in a command line
	Language  string
	Muted     bool
	// Extensions lets Extend work. A browser that runs already must agree, else Open
	// fails: see Busy.
	Extensions bool
	// Script runs in every page before its own ones, which can see it and undo it.
	Script string
	Events Events
}

// Status is why a page does not show.
type Status int32

const (
	StatusOK        Status = -1
	StatusCertFirst Status = 1 // to StatusCertLast, a certificate that proves nothing
	StatusCertLast  Status = 5
	StatusAborted   Status = 9
	StatusTimeout   Status = 7
	StatusOffline   Status = 11 // DISCONNECTED
	StatusNotFound  Status = 13 // no such name
	StatusCanceled  Status = 14 // by the page, the user or this program
)

// DialogKind is what a page asks with a dialog.
type DialogKind int32

const (
	DialogAlert DialogKind = iota
	DialogConfirm
	DialogPrompt
	DialogLeave // before the page closes
)
