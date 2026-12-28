package webview

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/x11"
)

// asBrowser makes the test program stand for Chrome: two pipes, and a window.
const asBrowser = "TIVILAUNCHER_TEST_AS_BROWSER"

func TestMain(m *testing.M) {
	if os.Getenv(asBrowser) != "" {
		beBrowser()
		return
	}
	os.Exit(m.Run())
}

func beBrowser() {
	class := ""
	for _, argument := range os.Args {
		if name, found := strings.CutPrefix(argument, "--class="); found {
			class = name
		}
	}
	conn, err := x11.Dial()
	if err != nil {
		os.Exit(1)
	}
	top := newWindow(conn, class, 0xFF0000)
	_ = conn.ChangeState(top, true, x11.Fullscreen)
	xproto.MapWindow(conn.Conn, top)
	f := newFake(os.NewFile(3, "in"), os.NewFile(4, "out"))
	f.answers["Page.reload"] = func(message) any { // a question of the browser
		xproto.MapWindow(conn.Conn, newWindow(conn, class, 0x00FF00))
		return params{}
	}
	f.answers["Browser.close"] = func(message) any { os.Exit(0); return nil }
	for {
		event, err := conn.WaitForEvent()
		if event == nil && err == nil {
			return
		}
		if e, ok := event.(xproto.ClientMessageEvent); ok { // WM_DELETE_WINDOW
			xproto.DestroyWindow(conn.Conn, e.Window)
		}
	}
}

func newWindow(c *x11.Conn, class string, colour uint32) xproto.Window {
	id, _ := xproto.NewWindowId(c.Conn)
	screen := xproto.Setup(c.Conn).DefaultScreen(c.Conn)
	xproto.CreateWindow(c.Conn, screen.RootDepth, id, c.Root, 10, 10, 300, 200, 0, xproto.WindowClassInputOutput, screen.RootVisual,
		xproto.CwBackPixel|xproto.CwEventMask, []uint32{colour, xproto.EventMaskStructureNotify})
	name := class + "\x00" + class + "\x00"
	xproto.ChangeProperty(c.Conn, xproto.PropModeReplace, id, c.Atom("WM_CLASS"), xproto.AtomString, 8, uint32(len(name)), []byte(name))
	_ = c.SetNumbers(id, "WM_PROTOCOLS", "ATOM", uint32(c.Atom("WM_DELETE_WINDOW")))
	return id
}

// TestWindow needs an X server, and is better with a window manager.
func TestWindow(t *testing.T) {
	conn, err := x11.Dial()
	if err != nil {
		t.Skip(err)
	}
	defer conn.Close()
	go func() {
		for {
			if event, err := conn.WaitForEvent(); event == nil && err == nil {
				return
			}
		}
	}()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := fmt.Sprintf("#!/bin/bash\n%s=1 exec -a \"$0\" %q \"$@\"\n", asBrowser, self) // as that of Google
	if err := os.WriteFile(filepath.Join(bin, "google-chrome-stable"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	host := newWindow(conn, "host", 0x0000FF)
	xproto.MapWindow(conn.Conn, host)
	time.Sleep(300 * time.Millisecond)

	type opened struct {
		view *View
		err  error
	}
	got, gone := make(chan opened, 1), make(chan bool, 1)
	if err := Open(Options{Window: uintptr(host), DataDir: filepath.Join(t.TempDir(), "p"), Events: Events{Crashed: func(g bool) { gone <- g }}},
		func(v *View, err error) { got <- opened{v, err} }); err != nil {
		t.Fatal(err)
	}
	o := next(t, got, "browser")
	if o.err != nil {
		t.Fatal(o.err)
	}
	children := func() []xproto.Window {
		tree, err := xproto.QueryTree(conn.Conn, host).Reply()
		if err != nil {
			t.Fatal(err)
		}
		return tree.Children
	}
	if err := o.view.Lay(Rect{20, 30, 220, 150}, 1); err != nil {
		t.Error(err)
	}
	time.Sleep(500 * time.Millisecond) // for a window manager that would want it back
	list := children()
	if len(list) != 2 { // and the one that takes the mouse
		t.Fatalf("%d windows in ours", len(list))
	}
	place, err := xproto.GetGeometry(conn.Conn, xproto.Drawable(list[0])).Reply()
	if err != nil || place.X != 20 || place.Y != 30 || place.Width != 200 || place.Height != 120 {
		t.Errorf("place: %+v, %v", place, err)
	}
	for _, w := range conn.Stacked() {
		if w == list[0] {
			t.Error("the window manager still looks after the page")
		}
	}
	if conn.Numbers(conn.Root, "_NET_CLIENT_LIST") != nil {
		before := len(conn.Stacked())
		o.view.Reload() // which opens a window
		time.Sleep(time.Second)
		if after := len(conn.Stacked()); after != before {
			t.Errorf("a window of the browser stays: %d, then %d", before, after)
		}
	}
	for _, yes := range []bool{false, true} {
		if err := o.view.Show(yes); err != nil {
			t.Error(err)
		}
		a, err := xproto.GetWindowAttributes(conn.Conn, list[0]).Reply()
		if err != nil || (a.MapState == xproto.MapStateUnmapped) == yes {
			t.Errorf("shown %v: %+v", yes, a)
		}
	}
	o.view.Close()
	select {
	case <-o.view.peer.done:
	case <-time.After(3 * time.Second):
		t.Error("the browser stays")
	}
	select {
	case <-gone:
		t.Error("a browser that was closed is said to have crashed")
	case <-time.After(100 * time.Millisecond):
	}
}
