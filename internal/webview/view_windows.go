package webview

import (
	"errors"
	"math"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Slots of the interfaces used, from WebView2.h.
const (
	slotCreateController = 3 // ICoreWebView2Environment
	slotCreateResponse   = 4

	slotSetVisible    = 4 // ICoreWebView2Controller4
	slotBoundsAndZoom = 11
	slotFocus         = 12
	slotOnGotFocus    = 15
	slotMoved         = 23
	slotClose         = 24
	slotWebView       = 25
	slotBackground    = 27
	slotDrop          = 37

	slotSettings       = 3 // ICoreWebView2_22
	slotSource         = 4
	slotNavigate       = 5
	slotOnStarting     = 7
	slotOnSource       = 11
	slotOnHistory      = 13
	slotOnCompleted    = 15
	slotOnFrame        = 17
	slotOnDialog       = 21
	slotOnPermission   = 23
	slotOnFailed       = 25
	slotAddScript      = 27
	slotReload         = 31
	slotCanBack        = 38
	slotCanForward     = 39
	slotBack           = 40
	slotForward        = 41
	slotReceiver       = 42
	slotStop           = 43
	slotOnNewWindow    = 44
	slotOnTitle        = 46
	slotTitle          = 48
	slotOnFullScreen   = 52
	slotFullScreen     = 54
	slotOnRequest      = 55
	slotOnClose        = 59
	slotOnDownload     = 75
	slotSetMuted       = 84
	slotOnPassword     = 97
	slotCallForSession = 99
	slotOnMenu         = 100
	slotProfile        = 105
	slotOnCertificate  = 106
	slotIcon           = 112
	slotOnScheme       = 117
	slotRequestFilter  = 123
)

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
	Arguments string // of Chromium
	Language  string
	Muted     bool
	// Extensions lets Extend work. A browser that runs already must agree, else Open
	// fails with ERROR_INVALID_STATE.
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

const (
	permissionDeny    = 2
	certificateCancel = 1
	everyResource     = 0
	// everySource includes the frames of other sites, and the workers.
	everySource = 0xFFFFFFFF
	pngFormat   = 0
	maxIcon     = 1 << 18
)

// View is a page in a window.
type View struct {
	environment, controller, web *object
	receivers                    []*object
	going, refused               string // address asked last, and one whose certificate is wrong
}

func invoke(proc uintptr, args ...uintptr) uintptr {
	result, _, _ := syscall.SyscallN(proc, args...)
	return result
}

// Open prepares a page in a window, and gives it once the browser has started.
func Open(o Options, ready func(*View, error)) error {
	return environment(o.DataDir, o.Arguments, o.Language, o.Extensions, func(env *object, err error) {
		if err != nil {
			ready(nil, err)
			return
		}
		err = with(func(result uintptr, created unsafe.Pointer) {
			if err := check(result); err != nil || created == nil {
				ready(nil, errors.Join(errors.New("no page in this window"), err))
				return
			}
			view, err := newView(env, (*object)(created), o)
			ready(view, err)
		}, func(h uintptr) error { return env.call(slotCreateController, o.Window, h) })
		if err != nil {
			ready(nil, err)
		}
	})
}

func newView(env, created *object, o Options) (*View, error) {
	v := &View{environment: env}
	var err error
	if v.controller, err = created.as(&iidController4); err != nil {
		return nil, errors.Join(errors.New("the WebView2 Runtime is too old"), err)
	}
	web, err := v.controller.object(slotWebView)
	if err != nil {
		return nil, err
	}
	defer web.release()
	if v.web, err = web.as(&iidWebView22); err != nil {
		return nil, errors.Join(errors.New("the WebView2 Runtime is too old"), err)
	}
	const black = 0xFF // opaque, before the page paints
	return v, errors.Join(
		v.controller.call(slotBackground, black),
		v.controller.set(slotDrop, false),
		v.web.set(slotSetMuted, o.Muted),
		v.settings(),
		v.script(o.Script),
		v.listen(o.Events),
	)
}

func (v *View) settings() error {
	basic, err := v.web.object(slotSettings)
	if err != nil {
		return err
	}
	defer basic.release()
	s, err := basic.as(&iidSettings8)
	if err != nil {
		return err
	}
	defer s.release()
	var errs []error
	for slot, on := range map[int]bool{
		6:  false, // web messages
		8:  false, // dialogs of the browser: the remote cannot use them
		10: false, // status bar
		12: false, // developer tools
		14: true,  // or their event is not told
		16: false, // objects of the program
		18: false, // zoom with the keyboard
		20: false, // its own error page
		24: false, // shortcuts of a browser
		26: false, // passwords kept
		28: false, // forms filled
		30: false, // zoom with two fingers
		32: false, // swipes
		36: true,  // SmartScreen
	} {
		errs = append(errs, s.set(slot, on))
	}
	return errors.Join(errs...)
}

func (v *View) script(source string) error {
	if source == "" {
		return nil
	}
	wide, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	return v.web.call(slotAddScript, uintptr(unsafe.Pointer(wide)), 0)
}

func (v *View) listen(e Events) error {
	changed := func(*object) {
		if e.Changed != nil {
			e.Changed()
		}
	}
	starting := func(frame bool) func(*object) {
		return func(args *object) { // address 3, cancel 8
			if e.Starting != nil && !e.Starting(args.text(3), frame) {
				_ = args.set(8, true)
			} else if !frame {
				v.going, v.refused = args.text(3), ""
			}
		}
	}
	tell := func(f func()) func(*object) {
		return func(*object) {
			if f != nil {
				f()
			}
		}
	}
	every, err := windows.UTF16PtrFromString("*")
	if err != nil {
		return err
	}
	on := v.web.on
	return errors.Join(
		on(slotOnStarting, starting(false)),
		on(slotOnFrame, starting(true)),
		on(slotOnSource, changed), on(slotOnHistory, changed), on(slotOnTitle, changed),
		on(slotOnCompleted, func(args *object) {
			status := StatusOK
			if args.number(3) == 0 {
				status = Status(args.number(4))
				if v.refused != "" && v.refused == v.going {
					status = StatusCertFirst // refusing it looks like giving up
				}
			}
			if e.Completed != nil {
				e.Completed(status)
			}
		}),
		on(slotOnNewWindow, func(args *object) { // address 3, handled 6
			_ = args.set(6, true)
			if e.NewWindow != nil {
				e.NewWindow(args.text(3))
			}
		}),
		on(slotOnPermission, func(args *object) {
			_ = args.call(7, permissionDeny)
			if a, err := args.as(&iidPermissionEvent3); err == nil {
				_ = a.set(12, false) // not remembered: another version may ask the user
				a.release()
			}
		}),
		on(slotOnDownload, func(args *object) {
			_ = args.set(5, true) // cancel
			_ = args.set(9, true) // without the window of the browser
			tell(e.Download)(nil)
		}),
		on(slotOnPassword, func(args *object) { _ = args.set(7, true) }),
		on(slotOnCertificate, func(args *object) {
			v.refused = args.text(4)
			_ = args.call(7, certificateCancel)
		}),
		on(slotOnScheme, func(args *object) { _ = args.set(7, true) }),
		on(slotOnMenu, func(args *object) {
			_ = args.set(8, true)
			tell(e.Menu)(nil)
		}),
		on(slotOnDialog, func(args *object) { v.dialog(args, e) }),
		on(slotOnFullScreen, func(*object) {
			if e.FullScreen != nil {
				e.FullScreen(v.web.number(slotFullScreen) != 0)
			}
		}),
		on(slotOnFailed, func(args *object) {
			// 0 is the browser, 1 the page, 2 a page that hangs; the others recover.
			if kind := args.number(3); kind <= 1 && e.Crashed != nil {
				e.Crashed(kind == 0)
			}
		}),
		on(slotOnClose, tell(e.Close)),
		v.controller.on(slotOnGotFocus, tell(e.Focused)),
		on(slotOnRequest, func(args *object) { v.request(args, e) }),
		v.web.call(slotRequestFilter, uintptr(unsafe.Pointer(every)), everyResource, everySource),
	)
}

func (v *View) request(args *object, e Events) {
	request, err := args.object(3)
	if err != nil {
		return
	}
	defer request.release()
	if e.Request == nil || !e.Request(request.text(3)) {
		return
	}
	reason, _ := windows.UTF16PtrFromString("Blocked")
	headers, _ := windows.UTF16PtrFromString("")
	var response *object
	const forbidden = 403
	if v.environment.call(slotCreateResponse, 0, forbidden, uintptr(unsafe.Pointer(reason)), uintptr(unsafe.Pointer(headers)), uintptr(unsafe.Pointer(&response))) != nil {
		return
	}
	defer response.release()
	_ = args.call(5, uintptr(unsafe.Pointer(response)))
}

// dialog lets the page wait without stopping the window.
func (v *View) dialog(args *object, e Events) {
	kind := DialogKind(args.number(4))
	if kind == DialogLeave {
		_ = args.call(6) // yes
		return
	}
	if e.Dialog == nil {
		return
	}
	deferral, err := args.object(10)
	if err != nil {
		return
	}
	_ = args.call(slotAddRef)
	answered := false
	e.Dialog(kind, args.text(5), args.text(7), func(ok bool, value string) {
		if answered {
			return
		}
		answered = true
		if ok {
			_ = args.setText(9, value)
			_ = args.call(6)
		}
		_ = deferral.call(3)
		deferral.release()
		args.release()
	})
}

// Close ends the page, and its browser if it was the last one.
func (v *View) Close() { _ = v.controller.call(slotClose) }

// Navigate goes to an address.
func (v *View) Navigate(address string) error { return v.web.setText(slotNavigate, address) }

func (v *View) Reload()          { _ = v.web.call(slotReload) }
func (v *View) Stop()            { _ = v.web.call(slotStop) }
func (v *View) Back()            { _ = v.web.call(slotBack) }
func (v *View) Forward()         { _ = v.web.call(slotForward) }
func (v *View) CanBack() bool    { return v.web.number(slotCanBack) != 0 }
func (v *View) CanForward() bool { return v.web.number(slotCanForward) != 0 }
func (v *View) Address() string  { return v.web.text(slotSource) }
func (v *View) Title() string    { return v.web.text(slotTitle) }

// Lay puts the page in a part of its window, in pixels. zoom is 1 for 100 %.
func (v *View) Lay(area windows.Rect, zoom float64) error {
	return v.controller.call(slotBoundsAndZoom, uintptr(unsafe.Pointer(&area)), uintptr(math.Float64bits(zoom)))
}

// Moved tells that the window has moved on the screen.
func (v *View) Moved() { _ = v.controller.call(slotMoved) }

// Focus gives the keyboard to the page.
func (v *View) Focus() { _ = v.controller.call(slotFocus, 0) }

// Show lets the page draw, or stops it.
func (v *View) Show(yes bool) error { return v.controller.set(slotSetVisible, yes) }

// Call uses a method of the DevTools protocol, in the page or in the session of one of
// its frames. Pages know nothing of it.
func (v *View) Call(session, method, params string, done func(result string, err error)) {
	texts := make([]*uint16, 3)
	for i, text := range []string{session, method, params} {
		wide, err := windows.UTF16PtrFromString(text)
		if err != nil {
			done("", err)
			return
		}
		texts[i] = wide
	}
	err := with(func(result uintptr, answer unsafe.Pointer) {
		done(windows.UTF16PtrToString((*uint16)(answer)), check(result))
	}, func(h uintptr) error {
		return v.web.call(slotCallForSession, uintptr(unsafe.Pointer(texts[0])), uintptr(unsafe.Pointer(texts[1])), uintptr(unsafe.Pointer(texts[2])), h)
	})
	if err != nil {
		done("", err)
	}
}

// On listens to an event of the DevTools protocol.
func (v *View) On(event string, happened func(session, params string)) error {
	name, err := windows.UTF16PtrFromString(event)
	if err != nil {
		return err
	}
	var receiver *object
	if err := v.web.call(slotReceiver, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&receiver))); err != nil {
		return err
	}
	v.receivers = append(v.receivers, receiver)
	return receiver.on(3, func(args *object) {
		session := ""
		if a, err := args.as(&iidDevToolsEvent2); err == nil {
			session = a.text(4)
			a.release()
		}
		happened(session, args.text(3))
	})
}

// Icon gives the PNG image of the site, or nothing.
func (v *View) Icon(done func([]byte)) {
	err := with(func(result uintptr, stream unsafe.Pointer) {
		if check(result) != nil || stream == nil {
			done(nil)
			return
		}
		done(read((*object)(stream)))
	}, func(h uintptr) error { return v.web.call(slotIcon, pngFormat, h) })
	if err != nil {
		done(nil)
	}
}

// read empties an IStream, unless it holds too much.
func read(stream *object) []byte {
	var all []byte
	for buffer := make([]byte, 1<<14); ; {
		var n uint32
		if stream.call(3, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), uintptr(unsafe.Pointer(&n))) != nil || len(all) > maxIcon {
			return nil
		}
		if n == 0 {
			return all
		}
		all = append(all, buffer[:n]...)
	}
}
