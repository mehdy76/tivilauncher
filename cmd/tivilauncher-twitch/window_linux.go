package main

import (
	"errors"
	"sync"
	"time"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/webview"
	"tivilauncher/internal/x11"
)

// settleTime is how long the windows stay in place before their order is looked at.
const settleTime = 50 * time.Millisecond

const stackingProperty = "_NET_CLIENT_LIST_STACKING"

// holder is a plain black window of ours, which belongs to the host. The browser of a
// stream is put inside: it can then be faded, and goes where the window goes.
type holder struct {
	conn    *x11.Conn
	id      xproto.Window
	resized func(webview.Rect)
	shown   func() // or moved among the others

	mu   sync.Mutex
	size webview.Rect
}

func newHolder(owner uintptr, resized func(webview.Rect), shown func()) (*holder, error) {
	conn, err := x11.Dial()
	if err != nil {
		return nil, err
	}
	h := &holder{conn: conn, resized: resized, shown: shown}
	if h.id, err = xproto.NewWindowId(conn.Conn); err == nil {
		screen := xproto.Setup(conn.Conn).DefaultScreen(conn.Conn)
		// Of the size of the screen, for the player never to think that it is small.
		err = xproto.CreateWindowChecked(conn.Conn, screen.RootDepth, h.id, conn.Root, 0, 0, screen.WidthInPixels, screen.HeightInPixels, 0,
			xproto.WindowClassInputOutput, screen.RootVisual, xproto.CwBackPixel|xproto.CwEventMask,
			[]uint32{screen.BlackPixel, xproto.EventMaskStructureNotify}).Check()
		h.size = webview.Rect{Right: int32(screen.WidthInPixels), Bottom: int32(screen.HeightInPixels)}
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	const name = "tivilauncher-twitch\x00TiviLauncher Twitch\x00"
	xproto.ChangeProperty(conn.Conn, xproto.PropModeReplace, h.id, conn.Atom("WM_CLASS"), xproto.AtomString, 8, uint32(len(name)), []byte(name))
	const placedByUs = 1 | 2 // position and size, or the window manager chooses
	hints := make([]uint32, 18)
	hints[0] = placedByUs
	err = errors.Join(conn.SetNumbers(h.id, "WM_NORMAL_HINTS", "WM_SIZE_HINTS", hints...), apps.Attach(uintptr(h.id), owner))
	if err != nil {
		conn.Close()
		return nil, err
	}
	xproto.ChangeWindowAttributes(conn.Conn, conn.Root, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
	go h.follow()
	return h, nil
}

// follow also tells when the order of the windows changes: a window can only be put above
// others once it is in that list, and Openbox mixes those of a group that it raises.
func (h *holder) follow() {
	stacking := h.conn.Atom(stackingProperty)
	restacked := time.AfterFunc(time.Hour, h.shown)
	defer restacked.Stop()
	for {
		event, err := h.conn.WaitForEvent()
		if event == nil && err == nil {
			return
		}
		switch e := event.(type) {
		case xproto.ConfigureNotifyEvent:
			size := webview.Rect{Right: int32(e.Width), Bottom: int32(e.Height)}
			h.mu.Lock()
			same := h.size == size
			h.size = size
			h.mu.Unlock()
			if e.Window == h.id && !same {
				h.resized(size)
			}
		case xproto.PropertyNotifyEvent:
			if e.Atom == stacking {
				restacked.Reset(settleTime)
			}
		}
	}
}

func (h *holder) area() webview.Rect {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.size
}

func (h *holder) show() { xproto.MapWindow(h.conn.Conn, h.id) }

func (h *holder) close() { h.conn.Close() } // the server then removes the window
