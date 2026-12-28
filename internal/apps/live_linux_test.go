package apps

import (
	"fmt"
	"image"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/config"
	"tivilauncher/internal/x11"
)

// The programs that the live tests open are copies of the test, which only show a
// window. Their names say how they behave.
const (
	polite   = "polite"
	stubborn = "stubborn" // does not close when asked to
	filling  = "filling"  // starts in full screen

	green = 0x20A040
	red   = 0xC03030
	blue  = 0x3040C0
)

func TestMain(m *testing.M) {
	switch name := filepath.Base(os.Args[0]); name {
	case polite, stubborn, filling:
		showWindow(name)
		return
	}
	os.Exit(m.Run())
}

func showWindow(name string) {
	c, err := x11.Dial()
	if err != nil {
		panic(err)
	}
	w := newWindow(c, map[string]uint32{polite: green, stubborn: red, filling: blue}[name], false)
	// Sizes that the window manager would respect.
	const smallest = 1 << 4
	_ = c.SetNumbers(w, "WM_NORMAL_HINTS", "WM_SIZE_HINTS", smallest, 0, 0, 0, 0, 800, 600, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	_ = c.SetNumbers(w, "WM_PROTOCOLS", "ATOM", uint32(c.Atom("WM_DELETE_WINDOW")))
	if name == filling {
		_ = c.ChangeState(w, true, x11.Fullscreen)
	}
	xproto.MapWindow(c.Conn, w)
	for {
		event, failure := c.WaitForEvent()
		if event == nil && failure == nil {
			return
		}
		if _, asked := event.(xproto.ClientMessageEvent); asked && name != stubborn {
			return
		}
	}
}

// newWindow makes a window of one colour, or an empty one when it is transparent.
func newWindow(c *x11.Conn, colour uint32, transparent bool) xproto.Window {
	w, _ := xproto.NewWindowId(c.Conn)
	screen := xproto.Setup(c.Conn).DefaultScreen(c.Conn)
	depth, visual := screen.RootDepth, screen.RootVisual
	if transparent {
		for _, d := range screen.AllowedDepths {
			if d.Depth == 32 {
				depth, visual = 32, d.Visuals[0].VisualId
			}
		}
	}
	colours, _ := xproto.NewColormapId(c.Conn)
	xproto.CreateColormap(c.Conn, xproto.ColormapAllocNone, colours, c.Root, visual)
	xproto.CreateWindow(c.Conn, depth, w, c.Root, 0, 0, 640, 360, 0, xproto.WindowClassInputOutput, visual,
		xproto.CwBackPixel|xproto.CwBorderPixel|xproto.CwColormap, []uint32{colour, 0, uint32(colours)})
	return w
}

// live returns the connection of the tests that move and close things on the screen:
// only for a display of their own.
func live(t *testing.T) *x11.Conn {
	t.Helper()
	if os.Getenv("DISPLAY") == "" || os.Getenv("TIVILAUNCHER_X11_TESTS") != "1" {
		t.Skip("set TIVILAUNCHER_X11_TESTS=1 on a display of their own, with openbox and picom")
	}
	c, err := x11.Shared()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// ownConnection is one whose events nobody wants.
func ownConnection(t *testing.T) *x11.Conn {
	t.Helper()
	c, err := x11.Dial()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			if event, failure := c.WaitForEvent(); event == nil && failure == nil {
				return
			}
		}
	}()
	t.Cleanup(c.Close)
	return c
}

// snapshot keeps what the screen shows, when APPS_SHOTS names a folder.
func snapshot(t *testing.T, name string) {
	t.Helper()
	if dir := os.Getenv("APPS_SHOTS"); dir != "" {
		if out, err := exec.Command("import", "-window", "root", "-resize", "50%", filepath.Join(dir, name+".png")).CombinedOutput(); err != nil {
			t.Errorf("import: %v, %s", err, out)
		}
	}
}

// colourAt returns what the screen shows at a point: what the compositor has drawn.
func colourAt(t *testing.T, c *x11.Conn, x, y int32) uint32 {
	t.Helper()
	gc, _ := xproto.NewGcontextId(c.Conn)
	pixmap, _ := xproto.NewPixmapId(c.Conn)
	xproto.CreatePixmap(c.Conn, xproto.Setup(c.Conn).DefaultScreen(c.Conn).RootDepth, pixmap, xproto.Drawable(c.Root), 1, 1)
	xproto.CreateGC(c.Conn, gc, xproto.Drawable(c.Root), xproto.GcSubwindowMode, []uint32{xproto.SubwindowModeIncludeInferiors})
	xproto.CopyArea(c.Conn, xproto.Drawable(c.Root), xproto.Drawable(pixmap), gc, int16(x), int16(y), 0, 0, 1, 1)
	reply, err := xproto.GetImage(c.Conn, xproto.ImageFormatZPixmap, xproto.Drawable(pixmap), 0, 0, 1, 1, 0xFFFFFF).Reply()
	xproto.FreePixmap(c.Conn, pixmap)
	xproto.FreeGC(c.Conn, gc)
	if err != nil {
		t.Fatal(err)
	}
	return xgb.Get32(reply.Data) & 0xFFFFFF
}

// shows waits for a colour at a point, give or take a little.
func shows(t *testing.T, c *x11.Conn, what string, x, y int32, want uint32) {
	t.Helper()
	var got uint32
	if !wait(func() bool {
		got = colourAt(t, c, x, y)
		for shift := 0; shift < 24; shift += 8 {
			if d := int(got>>shift&0xFF) - int(want>>shift&0xFF); max(d, -d) > 4 {
				return false
			}
		}
		return true
	}, 2*time.Second) {
		t.Errorf("%s: %06X at %d,%d instead of %06X", what, got, x, y, want)
	}
}

func mix(over, under, transparency uint32) (mixed uint32) {
	for shift := 0; shift < 24; shift += 8 {
		mixed |= ((over>>shift&0xFF)*(100-transparency) + (under>>shift&0xFF)*transparency) / 100 << shift
	}
	return mixed
}

func copyProgram(t *testing.T, to string) {
	t.Helper()
	in, err := os.Open("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

type bench struct {
	*testing.T
	c      *x11.Conn
	m      *Manager
	closed chan string
	apps   []config.App
}

func newBench(t *testing.T, names ...string) *bench {
	b := &bench{T: t, c: live(t), closed: make(chan string, 9)}
	dir := t.TempDir()
	for _, name := range names {
		app := config.App{ID: name, Exe: filepath.Join(dir, name)}
		copyProgram(t, app.Exe)
		b.apps = append(b.apps, app)
	}
	b.m = NewManager(b.apps, slog.New(slog.NewTextHandler(t.Output(), nil)), func() {}, func(id string, _ bool) { b.closed <- id })
	t.Cleanup(func() {
		for _, name := range names {
			b.m.Close(name)
		}
	})
	return b
}

func (b *bench) open(id string) uintptr {
	b.Helper()
	if err := b.m.Open(id); err != nil {
		b.Fatal(err)
	}
	if !wait(func() bool { return b.m.Active() == id }, 5*time.Second) {
		b.Fatalf("%s: %+v", id, b.m.States())
	}
	w := b.m.Window(id)
	if !wait(func() bool { return Foreground() == w }, 2*time.Second) {
		b.Errorf("%s did not come to the front", id)
	}
	return w
}

func (b *bench) place(id string, p Place) {
	b.Helper()
	front := Foreground()
	if err := b.m.Place(id, p); err != nil {
		b.Errorf("%s to %s: %v", id, p, err)
	}
	w := b.m.Window(id)
	if Topmost(w) != (p != Full) || Small(w) != (p != Full) || b.m.Strays(id, p) {
		b.Errorf("%s to %s: topmost %v, small %v, strays %v", id, p, Topmost(w), Small(w), b.m.Strays(id, p))
	}
	time.Sleep(50 * time.Millisecond)
	if now := Foreground(); now != front {
		b.Errorf("%s to %s: the focus moved from %x to %x", id, p, front, now)
	}
}

func (b *bench) do(err error) {
	b.Helper()
	if err != nil {
		b.Error(err)
	}
}

// page is the window of the launcher: transparent, but for a band at the top.
func (b *bench) page() uintptr {
	c := ownConnection(b.T)
	w := newWindow(c, 0, true)
	_ = c.ChangeState(w, true, x11.Fullscreen, x11.Above) // as Wails
	xproto.MapWindow(c.Conn, w)
	band, _ := xproto.NewWindowId(c.Conn)
	xproto.CreateWindow(c.Conn, 0, band, w, 0, 0, 1920, 60, 0, xproto.WindowClassInputOutput, 0, xproto.CwBackPixel, []uint32{0xFFFFFFFF})
	xproto.MapWindow(c.Conn, band)
	if !wait(func() bool { return b.c.Managed(w) }, 2*time.Second) {
		b.Fatal("the page does not show")
	}
	return uintptr(w)
}

func (b *bench) order(what string, handles ...uintptr) {
	b.Helper()
	var got []uintptr
	if !wait(func() bool {
		got = nil
		for _, w := range b.c.Stacked() {
			if slices.Contains(handles, uintptr(w)) {
				got = append(got, uintptr(w))
			}
		}
		return slices.Equal(got, handles)
	}, time.Second) {
		b.Errorf("%s: %x from the top instead of %x", what, got, handles)
	}
}

// The middle of the corner at the bottom right, and a point of the rest, in 1920x1080.
var corner, middle = image.Pt(1504, 846), image.Pt(700, 540)

func TestLivePlaces(t *testing.T) {
	b := newBench(t, polite, stubborn, filling)
	a, full := b.open(polite), b.open(filling)
	b.place(polite, Full)
	b.do(Focus(a))
	b.order("full screen", a, full)
	for _, p := range []Place{TopLeft, TopRight, BottomLeft, BottomRight} {
		b.place(polite, p)
	}
	b.place(filling, Full)
	b.do(Focus(full))
	if !b.c.State(xproto.Window(full), x11.Fullscreen) {
		t.Error("the application lost its full screen")
	}
	b.order("the corner over a full screen that has the keyboard", a, full)
	shows(t, b.c, "corner", int32(corner.X), int32(corner.Y), green)
	shows(t, b.c, "main", int32(middle.X), int32(middle.Y), blue)
	snapshot(t, "1-corner")

	for _, transparency := range []int{40, 0} {
		b.do(Fade(a, transparency))
		shows(t, b.c, "faded", int32(corner.X), int32(corner.Y), mix(green, blue, uint32(transparency)))
		snapshot(t, fmt.Sprintf("2-fade-%d", transparency))
	}
	SetTransparency(a, 30)
	if Transparency(a) != 30 || Transparency(full) != 0 {
		t.Error("told", Transparency(a))
	}

	// They change places, as the director does it.
	b.place(filling, BottomRight)
	b.place(polite, Full)
	b.do(Focus(a))
	b.order("swapped", full, a)
	shows(t, b.c, "swapped corner", int32(corner.X), int32(corner.Y), blue)
	shows(t, b.c, "swapped main", int32(middle.X), int32(middle.Y), green)
	b.place(polite, TopLeft)
	b.place(filling, Full)
	b.do(Focus(full))
	b.order("swapped back", a, full)

	// The same from the list of the applications, which keeps the keyboard.
	page := b.page()
	b.do(Overlay(page))
	b.do(Raise(page))
	b.place(filling, BottomRight)
	b.place(polite, Full)
	b.place(polite, TopLeft)
	b.place(filling, Full)
	b.do(OnTop(a))
	b.order("swapped under the page", a, page, full)
	b.do(Raise(page))
	b.order("the page over all", page, a, full)
	b.do(Focus(full))
	b.do(Lower(page))
	b.order("the page is gone", a, full, page)
	if !b.c.State(xproto.Window(full), x11.Fullscreen) {
		t.Error("the application did not get its full screen back")
	}
	if b.m.Window(polite) != a {
		t.Error("the small picture is no longer found")
	}
}

func TestLivePage(t *testing.T) {
	b := newBench(t, polite, filling)
	small, main := b.open(polite), b.open(filling)
	b.place(polite, BottomRight)
	b.place(filling, Full)
	page := b.page()
	b.do(Cover(page))
	b.do(Overlay(page))
	b.do(Lower(page))
	b.do(Focus(main))
	b.order("the page is below", small, main, page)
	shows(t, b.c, "no page", int32(middle.X), 20, blue)

	for range 2 {
		b.do(Raise(page))
		b.do(OnTop(small))
		if Foreground() != page || !InFront() || !Topmost(page) {
			t.Error("the page does not have the keyboard")
		}
		b.order("home over the video", small, page, main)
		shows(t, b.c, "band of the page", int32(middle.X), 20, 0xFFFFFF)
		shows(t, b.c, "video through the page", int32(middle.X), int32(middle.Y), blue)
		shows(t, b.c, "corner", int32(corner.X), int32(corner.Y), green)
		snapshot(t, "3-home")
		if r, err := b.c.Rect(xproto.Window(page)); err != nil || r != (rectangle{Right: 1920, Bottom: 1080}) {
			t.Errorf("the page is at %v, %v", r, err)
		}

		b.do(Under(small, page))
		b.order("a menu over the small picture", page, small, main)

		b.do(Focus(main))
		b.do(Lower(page))
		b.order("back to the video", small, main, page)
		if InFront() || Topmost(page) || Foreground() != main {
			t.Error("the page kept the front")
		}
	}
}

// Windows that go with another one, as those of the players.
func TestLiveAttached(t *testing.T) {
	b := newBench(t, polite)
	behind := b.open(polite)
	host := b.page()
	b.do(b.c.ChangeState(xproto.Window(host), false, x11.Above))
	b.do(Cover(host))
	b.do(Focus(host))
	c := ownConnection(t)
	attached := func(colour uint32, transparent bool) uintptr {
		w := newWindow(c, colour, transparent)
		c.Sync()
		b.do(Attach(uintptr(w), host))
		xproto.MapWindow(c.Conn, w)
		if !wait(func() bool { return b.c.Managed(w) }, 2*time.Second) {
			t.Fatal("not shown")
		}
		return uintptr(w)
	}
	menus := attached(0, true)
	b.do(Overlay(menus))
	one, two := attached(blue, false), attached(red, false)
	lay := func(first, second uintptr) {
		t.Helper()
		b.do(Lay(menus, host, 0, 0, 0, 1, 1))
		b.do(Lay(first, host, menus, 0.6, 0.6, 0.3, 0.3))
		b.do(Lay(second, host, first, 0, 0, 1, 1))
	}
	lay(two, one)
	b.order("two over one", menus, two, one, host, behind)
	shows(t, b.c, "small stream", 1440, 810, red)
	shows(t, b.c, "large stream", 400, 540, blue)
	lay(one, two)
	b.order("one over two", menus, one, two, host, behind)
	shows(t, b.c, "small stream", 1440, 810, blue)
	if Foreground() != host {
		t.Error("an attached window took the keyboard")
	}
	// One that had it before it was attached, as those that GTK shows at once.
	early := newWindow(c, green, false)
	xproto.MapWindow(c.Conn, early)
	if !wait(func() bool { return b.c.Managed(early) }, 2*time.Second) {
		t.Fatal("not shown")
	}
	b.do(b.c.Activate(early))
	b.do(Attach(uintptr(early), host))
	if !wait(func() bool { return Foreground() == host }, time.Second) {
		focus, _ := xproto.GetInputFocus(b.c.Conn).Reply()
		t.Errorf("the keyboard was not given back: %x is active, %x has it, host %x, early %x, behind %x, front %x", Foreground(), focus.Focus, host, early, behind, keyboardGuard.front)
	}
	xproto.DestroyWindow(c.Conn, early)
	c.Sync()
	// GTK asks for it by itself.
	for range 3 {
		b.do(b.c.Activate(xproto.Window(two)))
		time.Sleep(100 * time.Millisecond)
		if Foreground() != host {
			t.Error("an attached window kept the keyboard")
		}
	}
	lay(one, two)

	// Another application comes over all of them, then they come back.
	b.do(Focus(behind))
	b.order("behind", behind, menus, one, two, host)
	lay(one, two)
	b.order("still behind", behind, menus, one, two, host)
	lay(two, one)
	b.order("another order behind", behind, menus, two, one, host)
	lay(one, two)
	b.do(Focus(host))
	b.order("in front", menus, one, two, host, behind)

	Hide(one)
	shows(t, b.c, "hidden", 1440, 810, red)
	Hide(one)
	ShowBehind(one)
	shows(t, b.c, "shown again", 1440, 810, blue)
	b.order("shown again", menus, one, two, host, behind)

	SetPicture(host, 1, one)
	if Picture(host, 1) != one || Picture(host, 0) != host || Picture(host, 9) != host {
		t.Error("wrong pictures")
	}
}

func TestLivePreviews(t *testing.T) {
	b := newBench(t, polite, filling)
	small, main := b.open(polite), b.open(filling)
	b.place(polite, Full)
	b.do(Focus(small)) // over the other one, which is all covered
	page := b.page()
	b.do(Overlay(page))
	b.do(Raise(page))
	previews := NewPreviews(func() uintptr { return page })
	for range 2 {
		previews.Show([]Preview{{small, 0.1, 0.2, 0.3, 0.3}, {main, 0.6, 0.2, 0.3, 0.3}, {1, 0, 0, 1, 1}})
		if len(previews.thumbs) != 2 {
			t.Errorf("%d previews", len(previews.thumbs))
		}
	}
	shows(t, b.c, "first picture", 480, 378, green)
	shows(t, b.c, "covered window", 1440, 378, blue)
	shows(t, b.c, "beside", 960, 378, green)

	// Something that changes, in the covered window.
	inside, _ := xproto.NewWindowId(b.c.Conn)
	xproto.CreateWindow(b.c.Conn, 0, inside, xproto.Window(main), 480, 270, 960, 540, 0, xproto.WindowClassInputOutput, 0,
		xproto.CwBackPixel, []uint32{red})
	xproto.MapWindow(b.c.Conn, inside)
	shows(t, b.c, "what changed", 1440, 378, red)
	shows(t, b.c, "what did not", 1200, 378, blue)
	snapshot(t, "4-previews")

	previews.Show([]Preview{{main, 0, 0, 1, 1}})
	shows(t, b.c, "one large", 1800, 1000, blue)
	previews.Clear()
	if len(previews.thumbs) != 0 {
		t.Error("previews left")
	}
	shows(t, b.c, "cleared", 1440, 378, green)
}

func TestLiveClose(t *testing.T) {
	b := newBench(t, polite, stubborn)
	b.open(polite)
	b.open(stubborn)
	start := time.Now()
	b.m.Close(polite)
	if took := time.Since(start); took > time.Second {
		t.Errorf("the polite one took %v", took)
	}
	b.m.Close(stubborn)
	if took := time.Since(start); took < closeTimeout || b.m.Window(stubborn) != 0 {
		t.Errorf("the stubborn one took %v", took)
	}
	if one, two := <-b.closed, <-b.closed; one != polite || two != stubborn {
		t.Errorf("closed %s, %s", one, two)
	}
	for _, app := range b.apps { // started by somebody else
		command := exec.Command(app.Exe)
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		if !wait(func() bool { return b.m.Window(app.ID) != 0 }, 5*time.Second) {
			t.Fatal("no window")
		}
		b.m.Close(app.ID)
		if b.m.Window(app.ID) != 0 {
			t.Errorf("%s is still there", app.ID)
		}
		_ = command.Wait()
	}
}

// Real programs, one of them started by a script.
func TestLiveRealPrograms(t *testing.T) {
	c := live(t)
	for _, program := range []string{"xterm", "xclock"} {
		if _, err := exec.LookPath(program); err != nil {
			t.Skip(err)
		}
	}
	script := filepath.Join(t.TempDir(), "clock.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nxclock -digital -update 1 -geometry 600x400 &\nwait\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	list := []config.App{{ID: "term", Exe: "xterm"}, {ID: "clock", Exe: script}}
	m := NewManager(list, slog.New(slog.NewTextHandler(t.Output(), nil)), func() {}, func(string, bool) {})
	for _, app := range list {
		if err := m.Open(app.ID); err != nil {
			t.Fatal(err)
		}
		defer m.Close(app.ID)
		if !wait(func() bool { return m.Active() == app.ID }, 5*time.Second) {
			t.Fatalf("%+v", m.States())
		}
	}
	if err := m.Place("clock", TopRight); err != nil {
		t.Error(err)
	}
	if err := m.Place("term", Full); err != nil { // its size goes by whole characters
		t.Error(err)
	}
	if got := c.Class(xproto.Window(m.Window("term"))); !slices.Contains(got, "XTerm") {
		t.Errorf("term is %q", got)
	}
	time.Sleep(300 * time.Millisecond)
	snapshot(t, "5-real")
}
