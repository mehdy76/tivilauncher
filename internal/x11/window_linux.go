package x11

import (
	"bytes"
	"slices"
	"strings"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/res"
	"github.com/jezek/xgb/xproto"
)

// States of a window, for State and ChangeState.
const (
	Fullscreen  = "_NET_WM_STATE_FULLSCREEN"
	Above       = "_NET_WM_STATE_ABOVE"
	Below       = "_NET_WM_STATE_BELOW"
	MaximizedH  = "_NET_WM_STATE_MAXIMIZED_HORZ"
	MaximizedV  = "_NET_WM_STATE_MAXIMIZED_VERT"
	SkipTaskbar = "_NET_WM_STATE_SKIP_TASKBAR"
	SkipPager   = "_NET_WM_STATE_SKIP_PAGER"
)

// sourceTool says in a request that the user wants it, not the window itself: the window
// manager then obeys.
const sourceTool = 2

// longProperty is enough for all that is read here, in 32-bit units.
const longProperty = 4096

// Rect is a rectangle of the screen, in pixels.
type Rect struct{ Left, Top, Right, Bottom int32 }

func (c *Conn) Atom(name string) xproto.Atom {
	c.mu.Lock()
	atom, found := c.atoms[name]
	c.mu.Unlock()
	if found {
		return atom
	}
	reply, err := xproto.InternAtom(c.Conn, false, uint16(len(name)), name).Reply()
	if err != nil || reply == nil {
		return xproto.AtomNone
	}
	c.mu.Lock()
	c.atoms[name] = reply.Atom
	c.mu.Unlock()
	return reply.Atom
}

// Numbers returns a property made of 32-bit numbers, nil when it is not there.
func (c *Conn) Numbers(w xproto.Window, name string) []uint32 {
	reply, err := xproto.GetProperty(c.Conn, false, w, c.Atom(name), xproto.GetPropertyTypeAny, 0, longProperty).Reply()
	if err != nil || reply == nil || reply.Format != 32 {
		return nil
	}
	values := make([]uint32, reply.ValueLen)
	for i := range values {
		values[i] = xgb.Get32(reply.Value[4*i:])
	}
	return values
}

// Number returns the first number of a property, 0 when it is not there.
func (c *Conn) Number(w xproto.Window, name string) uint32 {
	if values := c.Numbers(w, name); len(values) > 0 {
		return values[0]
	}
	return 0
}

// Text returns a property made of text, "" when it is not there.
func (c *Conn) Text(w xproto.Window, name string) string {
	reply, err := xproto.GetProperty(c.Conn, false, w, c.Atom(name), xproto.GetPropertyTypeAny, 0, longProperty).Reply()
	if err != nil || reply == nil || reply.Format != 8 {
		return ""
	}
	return string(reply.Value)
}

// SetNumbers writes a property of the given type, such as "CARDINAL".
func (c *Conn) SetNumbers(w xproto.Window, name, kind string, values ...uint32) error {
	data := make([]byte, 4*len(values))
	for i, value := range values {
		xgb.Put32(data[4*i:], value)
	}
	return xproto.ChangePropertyChecked(c.Conn, xproto.PropModeReplace, w, c.Atom(name), c.Atom(kind), 32, uint32(len(values)), data).Check()
}

func (c *Conn) DeleteProperty(w xproto.Window, name string) {
	xproto.DeleteProperty(c.Conn, w, c.Atom(name))
}

// Ask sends a request about a window to the window manager.
func (c *Conn) Ask(w xproto.Window, name string, data ...uint32) error {
	return c.message(c.Root, w, xproto.EventMaskSubstructureNotify|xproto.EventMaskSubstructureRedirect, name, data)
}

// Tell sends a message to the program of a window.
func (c *Conn) Tell(w xproto.Window, name string, data ...uint32) error {
	return c.message(w, w, xproto.EventMaskNoEvent, name, data)
}

func (c *Conn) message(to, about xproto.Window, mask uint32, name string, data []uint32) error {
	event := xproto.ClientMessageEvent{
		Format: 32, Window: about, Type: c.Atom(name),
		Data: xproto.ClientMessageDataUnionData32New(append(slices.Clone(data), make([]uint32, 5-len(data))...)),
	}
	return xproto.SendEventChecked(c.Conn, false, to, mask, string(event.Bytes())).Check()
}

// Stacked returns the windows that the window manager looks after, the highest first.
func (c *Conn) Stacked() []xproto.Window {
	list := c.Numbers(c.Root, "_NET_CLIENT_LIST_STACKING")
	windows := make([]xproto.Window, len(list))
	for i, w := range list {
		windows[len(list)-1-i] = xproto.Window(w)
	}
	return windows
}

// Active returns the window in front, which has the keyboard, 0 when there is none.
func (c *Conn) Active() xproto.Window {
	return xproto.Window(c.Number(c.Root, "_NET_ACTIVE_WINDOW"))
}

// Managed reports whether the window manager looks after a window: it has been shown,
// and was not hidden since.
func (c *Conn) Managed(w xproto.Window) bool { return c.Number(w, "WM_STATE") != 0 }

// Iconic reports whether a window is minimised.
func (c *Conn) Iconic(w xproto.Window) bool {
	const iconic = 3
	return c.Number(w, "WM_STATE") == iconic
}

// Exists reports whether there is such a window.
func (c *Conn) Exists(w xproto.Window) bool {
	if w == 0 {
		return false
	}
	reply, err := xproto.GetWindowAttributes(c.Conn, w).Reply()
	return err == nil && reply != nil
}

// State reports whether a window has all the states.
func (c *Conn) State(w xproto.Window, states ...string) bool {
	has := c.Numbers(w, "_NET_WM_STATE")
	for _, state := range states {
		if !slices.Contains(has, uint32(c.Atom(state))) {
			return false
		}
	}
	return true
}

// ChangeState adds states to a window, or removes them. The window manager does it, or
// will read them when the window first shows.
func (c *Conn) ChangeState(w xproto.Window, add bool, states ...string) error {
	if !c.Managed(w) {
		has := c.Numbers(w, "_NET_WM_STATE")
		for _, state := range states {
			atom := uint32(c.Atom(state))
			has = slices.DeleteFunc(has, func(a uint32) bool { return a == atom })
			if add {
				has = append(has, atom)
			}
		}
		return c.SetNumbers(w, "_NET_WM_STATE", "ATOM", has...)
	}
	var action uint32
	if add {
		action = 1
	}
	for pair := range slices.Chunk(states, 2) {
		atoms := []uint32{uint32(c.Atom(pair[0])), 0}
		if len(pair) == 2 {
			atoms[1] = uint32(c.Atom(pair[1]))
		}
		if err := c.Ask(w, "_NET_WM_STATE", action, atoms[0], atoms[1], sourceTool); err != nil {
			return err
		}
	}
	return nil
}

// Rect returns where a window is on the screen, without the frame that the window
// manager may add.
func (c *Conn) Rect(w xproto.Window) (Rect, error) {
	size, err := xproto.GetGeometry(c.Conn, xproto.Drawable(w)).Reply()
	if err != nil {
		return Rect{}, err
	}
	at, err := xproto.TranslateCoordinates(c.Conn, w, c.Root, 0, 0).Reply()
	if err != nil {
		return Rect{}, err
	}
	x, y := int32(at.DstX), int32(at.DstY)
	return Rect{x, y, x + int32(size.Width), y + int32(size.Height)}, nil
}

// Move puts a window at a place of the screen.
func (c *Conn) Move(w xproto.Window, r Rect) error {
	width, height := uint32(max(1, r.Right-r.Left)), uint32(max(1, r.Bottom-r.Top))
	if c.Managed(w) {
		const northWest, all = 1, 0xF << 8 // x, y, width and height are given
		return c.Ask(w, "_NET_MOVERESIZE_WINDOW", northWest|all|sourceTool<<12, uint32(r.Left), uint32(r.Top), width, height)
	}
	return xproto.ConfigureWindowChecked(c.Conn, w,
		xproto.ConfigWindowX|xproto.ConfigWindowY|xproto.ConfigWindowWidth|xproto.ConfigWindowHeight,
		[]uint32{uint32(r.Left), uint32(r.Top), width, height}).Check()
}

// Restack puts a window above or below those that the window manager keeps at the same
// level.
func (c *Conn) Restack(w xproto.Window, above bool) error {
	mode := uint32(xproto.StackModeAbove)
	if !above {
		mode = xproto.StackModeBelow
	}
	if c.Managed(w) {
		return c.Ask(w, "_NET_RESTACK_WINDOW", sourceTool, 0, mode)
	}
	return xproto.ConfigureWindowChecked(c.Conn, w, xproto.ConfigWindowStackMode, []uint32{mode}).Check()
}

// Activate asks the window manager to bring a window to the front.
func (c *Conn) Activate(w xproto.Window) error {
	return c.Ask(w, "_NET_ACTIVE_WINDOW", sourceTool)
}

// Screen returns the screen that shows most of a window.
func (c *Conn) Screen(w xproto.Window) (Rect, error) {
	window, err := c.Rect(w)
	if err != nil {
		return Rect{}, err
	}
	screens := c.screens()
	if len(screens) == 0 {
		return c.Rect(c.Root)
	}
	best, most := screens[0], int64(-1)
	for _, s := range screens {
		width := min(s.Right, window.Right) - max(s.Left, window.Left)
		height := min(s.Bottom, window.Bottom) - max(s.Top, window.Top)
		if area := int64(max(0, width)) * int64(max(0, height)); area > most {
			best, most = s, area
		}
	}
	return best, nil
}

// screens returns those that are lit, the main one first.
func (c *Conn) screens() (list []Rect) {
	if !c.Has(RandR) {
		return nil
	}
	reply, err := randr.GetMonitors(c.Conn, c.Root, true).Reply()
	if err != nil || reply == nil {
		return nil
	}
	for _, m := range reply.Monitors {
		r := Rect{int32(m.X), int32(m.Y), int32(m.X) + int32(m.Width), int32(m.Y) + int32(m.Height)}
		if m.Primary {
			list = slices.Insert(list, 0, r)
		} else {
			list = append(list, r)
		}
	}
	return list
}

// PID returns the process that shows a window, 0 when nobody knows. The server knows
// better than the window: a program in a sandbox has another number there.
func (c *Conn) PID(w xproto.Window) int {
	if c.Has(Resource) {
		reply, err := res.QueryClientIds(c.Conn, 1, []res.ClientIdSpec{{Client: uint32(w), Mask: res.ClientIdMaskLocalClientPID}}).Reply()
		if err == nil && reply != nil {
			for _, id := range reply.Ids {
				if id.Spec.Mask&res.ClientIdMaskLocalClientPID != 0 && len(id.Value) > 0 && id.Value[0] != 0 {
					return int(id.Value[0])
				}
			}
		}
	}
	return int(c.Number(w, "_NET_WM_PID"))
}

// Class returns the two names that a program gives to the kind of a window.
func (c *Conn) Class(w xproto.Window) []string {
	return strings.FieldsFunc(c.Text(w, "WM_CLASS"), func(r rune) bool { return r == 0 })
}

// Title returns the title of a window.
func (c *Conn) Title(w xproto.Window) string {
	if title := c.Text(w, "_NET_WM_NAME"); title != "" {
		return title
	}
	return string(bytes.ToValidUTF8([]byte(c.Text(w, "WM_NAME")), nil))
}
