package webview

import (
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/x11"
)

// Chrome opens a window of its own. It is put inside ours, as a plain part of it: the
// window manager then has no say in its place, its height or the keyboard, and it follows
// ours everywhere, into a corner and behind the menus.

const (
	windowTime = 20 * time.Second
	windowPoll = 50 * time.Millisecond
	// managerTime is how long the window manager has to take a window, or to let it go.
	managerTime = time.Second
)

// guest is the window of a browser in one of ours.
type guest struct {
	conn    *x11.Conn
	host    xproto.Window
	pid     int
	class   string
	focused func()
	mouse   *mouse
	cover   xproto.Window // above that of the browser, see mouse_linux.go

	mu   sync.Mutex
	id   xproto.Window // 0 until it has come
	seen map[xproto.Window]bool
}

func newGuest(host uintptr, pid int, class string, focused func(), mouse *mouse) (*guest, error) {
	conn, err := x11.Dial()
	if err != nil {
		return nil, err
	}
	g := &guest{conn: conn, host: xproto.Window(host), pid: pid, class: class, focused: focused, mouse: mouse, seen: make(map[xproto.Window]bool)}
	if !conn.Exists(g.host) {
		conn.Close()
		return nil, errors.New("no window to show pages in")
	}
	err = xproto.ChangeWindowAttributesChecked(conn.Conn, conn.Root, xproto.CwEventMask,
		[]uint32{xproto.EventMaskPropertyChange | xproto.EventMaskSubstructureNotify}).Check()
	if err != nil {
		conn.Close()
		return nil, err
	}
	return g, nil
}

// watch looks for the windows of the browser until the connection closes. The first one
// is the page. The others are questions that nobody could answer with a remote.
func (g *guest) watch() {
	list := g.conn.Atom("_NET_CLIENT_LIST")
	for {
		event, err := g.conn.WaitForEvent()
		if event == nil && err == nil {
			return
		}
		switch e := event.(type) {
		case xproto.PropertyNotifyEvent:
			if e.Atom == list {
				g.dismiss()
			}
		case xproto.MotionNotifyEvent:
			g.mouse.moved(e)
		case xproto.ButtonPressEvent:
			g.mouse.press(e)
		case xproto.ButtonReleaseEvent:
			g.mouse.release(e)
		case xproto.FocusInEvent:
			g.mu.Lock()
			ours := e.Event == g.id
			g.mu.Unlock()
			if ours {
				g.focused()
			}
		}
	}
}

func (g *guest) owns(w xproto.Window) bool {
	return g.conn.PID(w) == g.pid || slices.Contains(g.conn.Class(w), g.class)
}

// candidates are the windows on the screen, with a window manager or without.
func (g *guest) candidates() []xproto.Window {
	if list := g.conn.Stacked(); len(list) > 0 {
		return list
	}
	tree, err := xproto.QueryTree(g.conn.Conn, g.conn.Root).Reply()
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(tree.Children, func(w xproto.Window) bool {
		a, err := xproto.GetWindowAttributes(g.conn.Conn, w).Reply()
		return err != nil || a.OverrideRedirect || a.MapState != xproto.MapStateViewable
	})
}

// dismiss closes the windows other than the page.
func (g *guest) dismiss() {
	g.mu.Lock()
	page := g.id
	g.mu.Unlock()
	if page == 0 {
		return
	}
	for _, w := range g.candidates() {
		if w == page || g.seen[w] {
			continue
		}
		g.seen[w] = true
		if g.owns(w) {
			_ = g.conn.Tell(w, "WM_PROTOCOLS", uint32(g.conn.Atom("WM_DELETE_WINDOW")), xproto.TimeCurrentTime)
		}
	}
}

// adopt waits for the window of the page and puts it in ours. over ends the wait.
func (g *guest) adopt(over <-chan struct{}) error {
	var found xproto.Window
	for deadline := time.Now().Add(windowTime); found == 0; {
		for _, w := range g.candidates() {
			if g.owns(w) {
				found = w
				break
			}
		}
		if found != 0 {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("the browser shows no window")
		}
		select {
		case <-over:
			return errGone
		case <-time.After(windowPoll):
		}
	}
	err := g.coverPage()
	if err != nil {
		return err
	}
	for range 3 { // the window manager may take it back once
		if err = g.take(found); err == nil {
			g.mu.Lock()
			g.id = found
			g.mu.Unlock()
			return nil
		}
	}
	return err
}

func (g *guest) take(w xproto.Window) error {
	c := g.conn
	// A window manager that has only begun to look after the window would finish later, and
	// put it back where it was.
	if len(c.Stacked()) > 0 {
		wait(func() bool { return c.Managed(w) })
	}
	// As a program that hides its window for good (ICCCM 4.1.4), and not only for a while.
	xproto.UnmapWindow(c.Conn, w)
	gone := xproto.UnmapNotifyEvent{Event: c.Root, Window: w}
	xproto.SendEvent(c.Conn, false, c.Root, xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, string(gone.Bytes()))
	wait(func() bool { return !c.Managed(w) })
	if err := xproto.ReparentWindowChecked(c.Conn, w, g.host, 0, 0).Check(); err != nil {
		return err
	}
	// Chrome must not think that it fills the screen, nor that it is minimised.
	c.DeleteProperty(w, "_NET_WM_STATE")
	c.DeleteProperty(w, "WM_STATE")
	_ = xproto.ChangeWindowAttributesChecked(c.Conn, w, xproto.CwEventMask, []uint32{xproto.EventMaskFocusChange}).Check()
	size, err := xproto.GetGeometry(c.Conn, xproto.Drawable(g.host)).Reply()
	if err != nil {
		return err
	}
	if err := g.configure(w, Rect{Right: int32(size.Width), Bottom: int32(size.Height)}); err != nil {
		return err
	}
	if err := g.mapBoth(w); err != nil {
		return err
	}
	tree, err := xproto.QueryTree(c.Conn, w).Reply()
	if err != nil {
		return err
	}
	if tree.Parent != g.host {
		return errors.New("the window manager keeps the window of the browser")
	}
	return nil
}

// leave tells Chrome that the mouse has gone. It saw it in its window before that was ours,
// and would show the tip of what comes there, for ever as the mouse of a TV does not move.
func (g *guest) leave(w xproto.Window) error {
	gone := xproto.LeaveNotifyEvent{Detail: xproto.NotifyDetailNonlinear, Root: g.conn.Root, Event: w, RootX: -1, RootY: -1,
		EventX: -1, EventY: -1, Mode: xproto.NotifyModeNormal, SameScreenFocus: 1}
	return xproto.SendEventChecked(g.conn.Conn, false, w, xproto.EventMaskNoEvent, string(gone.Bytes())).Check()
}

// wait gives the window manager some time to do something.
func wait(done func() bool) {
	for deadline := time.Now().Add(managerTime); !done() && time.Now().Before(deadline); {
		time.Sleep(windowPoll / 5)
	}
}

func (g *guest) configure(w xproto.Window, r Rect) error {
	const place = xproto.ConfigWindowX | xproto.ConfigWindowY | xproto.ConfigWindowWidth | xproto.ConfigWindowHeight
	at := []uint32{uint32(r.Left), uint32(r.Top), uint32(max(1, r.Right-r.Left)), uint32(max(1, r.Bottom-r.Top))}
	return errors.Join(
		xproto.ConfigureWindowChecked(g.conn.Conn, g.cover, place|xproto.ConfigWindowStackMode, append(slices.Clone(at), xproto.StackModeAbove)).Check(),
		xproto.ConfigureWindowChecked(g.conn.Conn, w, place|xproto.ConfigWindowBorderWidth|xproto.ConfigWindowSibling|xproto.ConfigWindowStackMode,
			append(at, 0, uint32(g.cover), xproto.StackModeBelow)).Check(),
	)
}

func (g *guest) lay(r Rect) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.id == 0 {
		return nil
	}
	return errors.Join(g.configure(g.id, r), g.leave(g.id)) // it looks for the mouse again
}

func (g *guest) show(yes bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if yes {
		return g.mapBoth(g.id)
	}
	return errors.Join(xproto.UnmapWindowChecked(g.conn.Conn, g.id).Check(), xproto.UnmapWindowChecked(g.conn.Conn, g.cover).Check())
}

// mapBoth shows the cover first: Chrome would find the mouse in its window, and show the
// tip of what is there, for ever as the mouse of a TV does not move.
func (g *guest) mapBoth(w xproto.Window) error {
	return errors.Join(xproto.MapWindowChecked(g.conn.Conn, g.cover).Check(), xproto.MapWindowChecked(g.conn.Conn, w).Check(), g.leave(w))
}

func (g *guest) close() { g.conn.Close() }
