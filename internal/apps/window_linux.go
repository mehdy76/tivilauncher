package apps

import (
	"fmt"
	"slices"
	"time"

	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/x11"
)

// How Openbox stacks: a window in full screen that has the keyboard is above those that
// must stay above, and any other one is below them. So the page of the launcher is
// maximised instead, for the small picture to go above it. An application may need its
// full screen, so the small pictures are made to go with it: see keepCorners.

const (
	// Properties of a window. cornerProperty says that it is in a corner, fullProperty
	// that it was in full screen before.
	cornerProperty       = "_TIVILAUNCHER_CORNER"
	fullProperty         = "_TIVILAUNCHER_FULL"
	pictureProperty      = "_TIVILAUNCHER_PICTURE" // and 2, 3, 4
	transparencyProperty = "_TIVILAUNCHER_TRANSPARENCY"
	fadedProperty        = "_TIVILAUNCHER_FADED"  // in percent
	hiddenProperty       = "_TIVILAUNCHER_HIDDEN" // by Hide
	opacityProperty      = "_NET_WM_WINDOW_OPACITY"
	ownerProperty        = "WM_TRANSIENT_FOR"
	attachedProperty     = "_TIVILAUNCHER_ATTACHED" // the owner given to Attach

	maxPictures = 4
	opaque      = 0xFFFFFFFF
)

const (
	// placeWait is how long an application may take to go where it is asked, and
	// placeSettle how long it must stay there: Electron may change its mind.
	placeWait   = 1500 * time.Millisecond
	placeRetry  = 200 * time.Millisecond
	placeSettle = 60 * time.Millisecond
	placePoll   = 10 * time.Millisecond
)

// rectangle is what x11 gives, in pixels.
type rectangle = x11.Rect

func with(handle uintptr, do func(c *x11.Conn, w xproto.Window) error) error {
	c, err := x11.Shared()
	if err != nil {
		return err
	}
	if w := xproto.Window(handle); c.Exists(w) {
		return do(c, w)
	}
	return fmt.Errorf("there is no window %#x", handle)
}

// loosen removes the sizes that a program accepts: the window manager would respect
// them, unlike Windows.
func loosen(c *x11.Conn, w xproto.Window) {
	const (
		name   = "WM_NORMAL_HINTS"
		limits = 1<<4 | 1<<5 | 1<<6 | 1<<7 | 1<<8 // smallest, largest, step, shape, base
	)
	if hints := c.Numbers(w, name); len(hints) > 0 && hints[0]&limits != 0 {
		hints[0] &^= limits
		_ = c.SetNumbers(w, name, "WM_SIZE_HINTS", hints...)
	}
}

// Cover makes a borderless window fill its screen exactly.
func Cover(handle uintptr) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		if c.State(w, x11.Fullscreen) {
			return nil
		}
		return fill(c, w)
	})
}

// fill maximises a window. Without decoration nor taskbar, it is the whole screen.
func fill(c *x11.Conn, w xproto.Window) error {
	screen, err := c.Screen(w)
	if err != nil {
		return err
	}
	loosen(c, w)
	if err := c.Move(w, screen); err != nil {
		return err
	}
	return c.ChangeState(w, true, x11.MaximizedH, x11.MaximizedV)
}

func (*linuxSystem) place(handle window, p Place) error {
	return with(uintptr(handle), func(c *x11.Conn, w xproto.Window) error {
		screen, err := c.Screen(w)
		if err != nil {
			return err
		}
		want, err := inPlace(screen, p)
		if err != nil {
			return err
		}
		if c.Iconic(w) {
			if err := xproto.MapWindowChecked(c.Conn, w).Check(); err != nil {
				return err
			}
		}
		loosen(c, w)
		front := c.Active()
		if p == Full {
			err = enlarge(c, w)
		} else {
			err = shrink(c, w, want)
		}
		if err != nil {
			return err
		}
		return settle(c, w, front, want, p)
	})
}

// shrink puts a window in a corner, above the others.
func shrink(c *x11.Conn, w xproto.Window, want rectangle) error {
	if c.State(w, x11.Fullscreen) {
		if err := c.SetNumbers(w, fullProperty, "CARDINAL", 1); err != nil {
			return err
		}
	}
	if err := c.SetNumbers(w, cornerProperty, "CARDINAL", 1); err != nil {
		return err
	}
	// In full screen the window manager refuses any other size, so the application must
	// leave it, and is told so.
	if err := c.ChangeState(w, false, x11.Fullscreen, x11.MaximizedH, x11.MaximizedV); err != nil {
		return err
	}
	if err := c.Move(w, want); err != nil {
		return err
	}
	if err := c.ChangeState(w, true, x11.Above); err != nil {
		return err
	}
	return c.Restack(w, true)
}

// enlarge puts a window over the whole screen, above the others but the small pictures.
func enlarge(c *x11.Conn, w xproto.Window) error {
	if c.Number(w, cornerProperty) != 0 {
		c.DeleteProperty(w, ownerProperty)
		c.DeleteProperty(w, cornerProperty)
	}
	if err := c.ChangeState(w, false, x11.Above); err != nil {
		return err
	}
	if c.Number(w, fullProperty) != 0 {
		c.DeleteProperty(w, fullProperty)
		if err := c.ChangeState(w, true, x11.Fullscreen); err != nil {
			return err
		}
	} else if !c.State(w, x11.Fullscreen) {
		if err := fill(c, w); err != nil {
			return err
		}
	}
	keepCorners(c, w)
	return c.Restack(w, true)
}

// keepCorners makes the small pictures go with the window that fills the screen: the
// window manager then keeps them above it, even in full screen with the keyboard.
func keepCorners(c *x11.Conn, main xproto.Window) {
	for _, w := range c.Stacked() {
		if w != main && c.Number(w, cornerProperty) != 0 {
			_ = c.SetNumbers(w, ownerProperty, "WINDOW", uint32(main))
		}
	}
}

// settle waits until a window is in its place, and asks again meanwhile. The keyboard
// stays where it was: Openbox gives it to a window that goes to full screen.
func settle(c *x11.Conn, w, front xproto.Window, want rectangle, p Place) error {
	var got rectangle
	var right time.Time // since when it is there
	start := time.Now()
	asked := start
	for ; time.Since(start) < placeWait; time.Sleep(placePoll) {
		var err error
		if got, err = c.Rect(w); err != nil {
			return err
		}
		if front != 0 && front != w && c.Active() == w {
			// Directly, since the window manager would also raise it.
			xproto.SetInputFocus(c.Conn, xproto.InputFocusPointerRoot, front, xproto.TimeCurrentTime)
		}
		if near(got, want) {
			if right.IsZero() {
				right = time.Now()
			}
			if time.Since(right) >= placeSettle {
				return nil
			}
			continue
		}
		right = time.Time{}
		if time.Since(asked) >= placeRetry {
			asked = time.Now()
			loosen(c, w)
			if p != Full {
				_ = c.ChangeState(w, false, x11.Fullscreen, x11.MaximizedH, x11.MaximizedV)
			}
			_ = c.Move(w, want)
		}
	}
	return fmt.Errorf("the application stays at %v instead of %v", got, want)
}

// strays reports whether a window left its place by itself.
func (*linuxSystem) strays(handle window, p Place) (away bool) {
	_ = with(uintptr(handle), func(c *x11.Conn, w xproto.Window) error {
		screen, err := c.Screen(w)
		if err != nil {
			return err
		}
		want, err := inPlace(screen, p)
		if err != nil {
			return err
		}
		got, err := c.Rect(w)
		away = err == nil && !near(got, want)
		return err
	})
	return away
}

// Topmost reports whether a window stays above the others, as in a corner.
func Topmost(handle uintptr) (above bool) {
	_ = with(handle, func(c *x11.Conn, w xproto.Window) error {
		above = c.State(w, x11.Above)
		return nil
	})
	return above
}

// Fade shows what is behind a window through it, by a percentage: at 100, nothing of the
// window can be seen, but its program still draws it. At 0, the window is as it was
// before.
func Fade(handle uintptr, transparency int) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		transparency = min(max(transparency, 0), 100)
		if int(c.Number(w, fadedProperty)) == transparency {
			return nil
		}
		if err := c.SetNumbers(w, fadedProperty, "CARDINAL", uint32(transparency)); err != nil {
			return err
		}
		return applyOpacity(c, w)
	})
}

// applyOpacity tells the compositor what Fade and Hide chose.
func applyOpacity(c *x11.Conn, w xproto.Window) error {
	transparency := c.Number(w, fadedProperty)
	if c.Number(w, hiddenProperty) != 0 {
		transparency = 100
	}
	if transparency == 0 {
		c.DeleteProperty(w, opacityProperty)
		return nil
	}
	return c.SetNumbers(w, opacityProperty, "CARDINAL", uint32(uint64(opaque)*uint64(100-transparency)/100))
}

// SetTransparency tells a window how transparent its small pictures must be, for a
// program that shows them in windows of its own. It reads it with Transparency.
func SetTransparency(handle uintptr, percent int) {
	_ = with(handle, func(c *x11.Conn, w xproto.Window) error {
		return c.SetNumbers(w, transparencyProperty, "CARDINAL", uint32(max(0, percent)))
	})
}

// Transparency returns what SetTransparency last told a window.
func Transparency(handle uintptr) (percent int) {
	_ = with(handle, func(c *x11.Conn, w xproto.Window) error {
		percent = int(c.Number(w, transparencyProperty))
		return nil
	})
	return percent
}

// Overlay prepares a window of this program to be shown transparent above the
// applications. It must have been made with a transparent background.
func Overlay(handle uintptr) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		if err := bare(c, w); err != nil {
			return err
		}
		if !c.State(w, x11.Fullscreen) {
			return nil
		}
		if err := c.ChangeState(w, false, x11.Fullscreen); err != nil {
			return err
		}
		return fill(c, w)
	})
}

// bare removes the frame of a window, and its place in the lists of windows.
func bare(c *x11.Conn, w xproto.Window) error {
	const hasDecorations = 2
	const hints = "_MOTIF_WM_HINTS"
	if err := c.SetNumbers(w, hints, hints, hasDecorations, 0, 0, 0, 0); err != nil {
		return err
	}
	return c.ChangeState(w, true, x11.SkipTaskbar, x11.SkipPager)
}

// Raise puts a window over the whole screen, above everything, with the focus.
func Raise(handle uintptr) error {
	err := with(handle, func(c *x11.Conn, w xproto.Window) error {
		if err := c.ChangeState(w, false, x11.Fullscreen); err != nil {
			return err
		}
		if err := c.ChangeState(w, true, x11.Above); err != nil {
			return err
		}
		if err := fill(c, w); err != nil {
			return err
		}
		return c.Restack(w, true)
	})
	if err != nil {
		return err
	}
	return Focus(handle)
}

// Lower puts a window below all the others. It keeps the focus if it had it.
func Lower(handle uintptr) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		if err := c.ChangeState(w, false, x11.Above); err != nil {
			return err
		}
		return c.Restack(w, false)
	})
}

// Under puts a window right below another one, without the focus.
func Under(handle, other uintptr) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		if !c.Exists(xproto.Window(other)) {
			return fmt.Errorf("there is no window %#x", other)
		}
		// Openbox knows no "right below": both go up, in this order.
		if c.State(xproto.Window(other), x11.Above) {
			if err := c.ChangeState(w, true, x11.Above); err != nil {
				return err
			}
		}
		if err := c.Restack(w, true); err != nil {
			return err
		}
		return c.Restack(xproto.Window(other), true)
	})
}

// OnTop puts a window above everything, without the focus.
func OnTop(handle uintptr) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		if err := c.ChangeState(w, true, x11.Above); err != nil {
			return err
		}
		return c.Restack(w, true)
	})
}

// Attach makes a window of this program part of another one, its owner: it stays
// above it, moves up and down with it, and is no application of its own.
func Attach(handle, owner uintptr) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		for _, name := range []string{ownerProperty, attachedProperty} {
			if err := c.SetNumbers(w, name, "WINDOW", uint32(owner)); err != nil {
				return err
			}
		}
		refuseKeyboard(c, w)
		if err := keyboardGuard.watch(w); err != nil {
			return err
		}
		return bare(c, w)
	})
}

// refuseKeyboard keeps the window manager from giving the keyboard to a window when it
// shows: its owner has it.
func refuseKeyboard(c *x11.Conn, w xproto.Window) {
	const inputHint = 1
	hints := c.Numbers(w, "WM_HINTS")
	if len(hints) < 2 {
		hints = make([]uint32, 9)
	}
	if hints[0]&inputHint == 0 || hints[1] != 0 {
		hints[0], hints[1] = hints[0]|inputHint, 0
		_ = c.SetNumbers(w, "WM_HINTS", "WM_HINTS", hints...)
	}
	protocols, takeFocus := c.Numbers(w, "WM_PROTOCOLS"), uint32(c.Atom("WM_TAKE_FOCUS"))
	if slices.Contains(protocols, takeFocus) {
		_ = c.SetNumbers(w, "WM_PROTOCOLS", "ATOM", slices.DeleteFunc(protocols, func(a uint32) bool { return a == takeFocus })...)
	}
}

// Lay moves a window, without the focus, to a part of the rectangle of another one
// given as fractions, and right below a third one, 0 to leave its height as it is.
func Lay(handle, in, under uintptr, x, y, width, height float64) error {
	return with(handle, func(c *x11.Conn, w xproto.Window) error {
		r, err := c.Rect(xproto.Window(in))
		if err != nil {
			return err
		}
		want := part(r, x, y, width, height)
		if got, err := c.Rect(w); err != nil || got != want {
			loosen(c, w)
			if err := c.Move(w, want); err != nil {
				return err
			}
		}
		if under == 0 {
			return nil
		}
		return layUnder(c, w, xproto.Window(under))
	})
}

// layUnder puts a window right below another one of the same owner.
func layUnder(c *x11.Conn, w, above xproto.Window) error {
	owner := c.Number(w, attachedProperty)
	if owner == 0 || c.Number(above, attachedProperty) != owner {
		return nil // they do not go together
	}
	order := c.Stacked()
	if at, top := slices.Index(order, w), slices.Index(order, above); at < 0 || top < 0 || at == top+1 {
		return nil // not shown yet, or already there
	}
	// Openbox knows no "right below", but puts what goes up above all that has the same
	// owner. So this one goes up, then those that must be above it, from the lowest.
	list := []xproto.Window{w}
	for _, other := range slices.Backward(order[:slices.Index(order, above)+1]) {
		if other != w && c.Number(other, attachedProperty) == owner {
			list = append(list, other)
		}
	}
	// What covered the whole group does it again.
	list = append(list, covering(c, order, owner)...)
	for _, other := range list {
		if err := c.Restack(other, true); err != nil {
			return err
		}
	}
	return nil
}

// covering returns the windows above those of an owner, the lowest first.
func covering(c *x11.Conn, order []xproto.Window, owner uint32) (list []xproto.Window) {
	for _, w := range order {
		if uint32(w) == owner || c.Number(w, attachedProperty) == owner {
			break
		}
		list = append(list, w)
	}
	slices.Reverse(list)
	return list
}

// Small reports whether a window is the small picture in a corner of its screen.
func Small(handle uintptr) (small bool) {
	_ = with(handle, func(c *x11.Conn, w xproto.Window) error {
		screen, err := c.Screen(w)
		if err != nil {
			return err
		}
		r, err := c.Rect(w)
		small = err == nil && (r.Right-r.Left)*2 < screen.Right-screen.Left
		return err
	})
	return small
}

func pictureName(i int) string {
	if i == 0 {
		return pictureProperty
	}
	return fmt.Sprintf("%s%d", pictureProperty, i+1)
}

// SetPicture names the window that shows the i-th thing that a window plays, for
// Picture, or 0 for none.
func SetPicture(handle uintptr, i int, picture uintptr) {
	_ = with(handle, func(c *x11.Conn, w xproto.Window) error {
		return c.SetNumbers(w, pictureName(i), "WINDOW", uint32(picture))
	})
}

// Picture returns the window to draw as the i-th live picture of another one: itself,
// unless its program plays in windows attached to it.
func Picture(handle uintptr, i int) uintptr {
	if i < 0 || i >= maxPictures {
		return handle
	}
	c, err := x11.Shared()
	if err != nil {
		return handle
	}
	if picture := xproto.Window(c.Number(xproto.Window(handle), pictureName(i))); c.Exists(picture) {
		return uintptr(picture)
	}
	return handle
}

// Hide hides a window of this program without telling its page, which goes on drawing.
// It stays there, transparent, and lets the mouse through: GTK would notice anything else.
func Hide(handle uintptr) {
	_ = with(handle, func(c *x11.Conn, w xproto.Window) error {
		if c.Number(w, hiddenProperty) != 0 {
			return nil
		}
		_ = c.SetNumbers(w, hiddenProperty, "CARDINAL", 1)
		letThrough(c, w)
		return applyOpacity(c, w)
	})
}

// ShowBehind shows a hidden window without the focus, at the height it had.
func ShowBehind(handle uintptr) {
	_ = with(handle, func(c *x11.Conn, w xproto.Window) error {
		if c.Number(w, hiddenProperty) == 0 {
			return nil
		}
		c.DeleteProperty(w, hiddenProperty)
		if c.Has(x11.Shape) {
			shape.Mask(c.Conn, shape.SoSet, shape.SkInput, w, 0, 0, xproto.PixmapNone)
		}
		return applyOpacity(c, w)
	})
}

// letThrough gives a window no place where it gets the mouse.
func letThrough(c *x11.Conn, w xproto.Window) {
	if c.Has(x11.Shape) {
		shape.Rectangles(c.Conn, shape.SoSet, shape.SkInput, xproto.ClipOrderingUnsorted, w, 0, 0, nil)
	}
}
