package apps

import (
	"sync"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/x11"
)

// guard gives the keyboard back when an attached window takes it: GTK asks for it each
// time it shows a window, whatever was told before.
type guard struct {
	mu    sync.Mutex
	conn  *x11.Conn     // nil until the first attached window
	front xproto.Window // the last one to have the keyboard, but for the attached ones
}

var keyboardGuard guard

// watch must be called for each attached window.
func (g *guard) watch(w xproto.Window) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.conn == nil {
		c, err := x11.Dial()
		if err != nil {
			return err
		}
		xproto.ChangeWindowAttributes(c.Conn, c.Root, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
		g.conn = c
		go g.run(c)
	}
	err := xproto.ChangeWindowAttributesChecked(g.conn.Conn, w, xproto.CwEventMask, []uint32{xproto.EventMaskFocusChange}).Check()
	g.look(g.conn) // it may have had the keyboard before it was attached
	return err
}

// look notes which window has the keyboard, or takes it from an attached one.
func (g *guard) look(c *x11.Conn) {
	switch w := c.Active(); {
	case w == 0:
	case c.Number(w, attachedProperty) != 0:
		g.giveBack(c, w)
	default:
		g.front = w
	}
}

func (g *guard) giveBack(c *x11.Conn, from xproto.Window) {
	to := g.front
	if to == 0 || !c.Exists(to) || c.Number(to, attachedProperty) != 0 {
		to = xproto.Window(c.Number(from, attachedProperty))
	}
	if to != 0 {
		// Directly, since the window manager would also raise it.
		xproto.SetInputFocus(c.Conn, xproto.InputFocusPointerRoot, to, xproto.TimeCurrentTime)
	}
}

func (g *guard) run(c *x11.Conn) {
	active := c.Atom("_NET_ACTIVE_WINDOW")
	for {
		event, failure := c.WaitForEvent()
		switch e := event.(type) {
		case nil:
			if failure == nil {
				g.mu.Lock()
				g.conn = nil
				g.mu.Unlock()
				return
			}
		case xproto.PropertyNotifyEvent:
			if e.Atom == active {
				g.mu.Lock()
				g.look(c)
				g.mu.Unlock()
			}
		case xproto.FocusInEvent:
			if e.Mode == xproto.NotifyModeGrab || e.Mode == xproto.NotifyModeUngrab || e.Detail == xproto.NotifyDetailPointer {
				continue // the keyboard is lent for a hotkey, or is another window's
			}
			g.mu.Lock()
			g.giveBack(c, e.Event)
			g.mu.Unlock()
		}
	}
}
