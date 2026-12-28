package main

import (
	"github.com/jezek/xgb/xproto"
	"github.com/wailsapp/wails/v3/pkg/events"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/x11"
)

// The picture is a part of the host: it goes where the host goes, and what draws or fades
// the host does the same with the picture. The window manager knows nothing of it.

// pageLoaded is told once the page of a window has loaded.
var pageLoaded = events.Linux.WindowLoadFinished

// newPicture makes the plain window that mpv draws in, inside its owner.
func newPicture(owner uintptr) (uintptr, error) {
	c, err := x11.Shared()
	if err != nil {
		return 0, err
	}
	id, err := xproto.NewWindowId(c.Conn)
	if err != nil {
		return 0, err
	}
	screen := xproto.Setup(c.Conn).DefaultScreen(c.Conn)
	// In the colours of the screen, whatever those of the host: mpv asks for them, and they
	// have no transparency.
	colours, err := xproto.NewColormapId(c.Conn)
	if err != nil {
		return 0, err
	}
	if err := xproto.CreateColormapChecked(c.Conn, xproto.ColormapAllocNone, colours, c.Root, screen.RootVisual).Check(); err != nil {
		return 0, err
	}
	err = xproto.CreateWindowChecked(c.Conn, screen.RootDepth, id, xproto.Window(owner), 0, 0, 1, 1, 0,
		xproto.WindowClassInputOutput, screen.RootVisual, xproto.CwBackPixel|xproto.CwBorderPixel|xproto.CwColormap,
		[]uint32{screen.BlackPixel, screen.BlackPixel, uint32(colours)}).Check()
	if err != nil {
		return 0, err
	}
	return uintptr(id), xproto.MapWindowChecked(c.Conn, id).Check()
}

// tellPicture has nothing to tell: what draws the host draws its parts.
func tellPicture(host, picture uintptr) {}

func layPicture(picture, host, _ uintptr) error {
	c, err := x11.Shared()
	if err != nil {
		return err
	}
	r, err := c.Rect(xproto.Window(host))
	if err != nil {
		return err
	}
	return xproto.ConfigureWindowChecked(c.Conn, xproto.Window(picture),
		xproto.ConfigWindowX|xproto.ConfigWindowY|xproto.ConfigWindowWidth|xproto.ConfigWindowHeight|xproto.ConfigWindowStackMode,
		[]uint32{0, 0, uint32(max(1, r.Right-r.Left)), uint32(max(1, r.Bottom-r.Top)), xproto.StackModeAbove}).Check()
}

func fadePicture(_, host uintptr, transparency int, _ bool) error {
	return apps.Fade(host, transparency)
}
