package desktop

import (
	"slices"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// BringForward shows the window that another instance has opened. Without an X
// server, or without such a window, it does nothing.
func BringForward(title string) {
	conn, err := xgb.NewConn()
	if err != nil {
		return
	}
	defer conn.Close()
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	window := titled(conn, root, title)
	if window == 0 {
		return
	}
	// The window manager shows and focuses it, if there is one.
	if active, err := atom(conn, "_NET_ACTIVE_WINDOW"); err == nil {
		event := xproto.ClientMessageEvent{
			Format: 32, Window: window, Type: active,
			// 2: the request comes from a tool of the user, not from the window.
			Data: xproto.ClientMessageDataUnionData32New([]uint32{2, 0, 0, 0, 0}),
		}
		_ = xproto.SendEventChecked(conn, false, root,
			xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, string(event.Bytes())).Check()
	}
	// Without one.
	_ = xproto.MapWindowChecked(conn, window).Check()
	_ = xproto.ConfigureWindowChecked(conn, window, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove}).Check()
	_ = xproto.SetInputFocusChecked(conn, xproto.InputFocusPointerRoot, window, xproto.TimeCurrentTime).Check()
}

func atom(conn *xgb.Conn, name string) (xproto.Atom, error) {
	reply, err := xproto.InternAtom(conn, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0, err
	}
	return reply.Atom, nil
}

// titled returns the window that has this title, or 0. A window manager may have
// put it in a frame, so what is below the root is looked through.
func titled(conn *xgb.Conn, root xproto.Window, title string) xproto.Window {
	netName, err := atom(conn, "_NET_WM_NAME")
	if err != nil {
		return 0
	}
	level := []xproto.Window{root}
	for range 4 { // deeper are the parts of the windows
		var next []xproto.Window
		for _, parent := range level {
			tree, err := xproto.QueryTree(conn, parent).Reply()
			if err != nil {
				continue // closed meanwhile
			}
			next = append(next, tree.Children...)
		}
		i := slices.IndexFunc(next, func(window xproto.Window) bool {
			for _, property := range []xproto.Atom{netName, xproto.AtomWmName} {
				reply, err := xproto.GetProperty(conn, false, window, property, xproto.GetPropertyTypeAny, 0, 256).Reply()
				if err == nil && string(reply.Value) == title {
					return true
				}
			}
			return false
		})
		if i >= 0 {
			return next[i]
		}
		level = next
	}
	return 0
}
