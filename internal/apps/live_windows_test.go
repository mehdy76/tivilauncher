package apps

import (
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/config"
)

var (
	procDefWindowProc = user32.NewProc("DefWindowProcW")
	procGetMessage    = user32.NewProc("GetMessageW")
)

// TestMain is also the program that the live test opens: a copy of the test,
// which only shows a window.
func TestMain(m *testing.M) {
	_, _, _ = user32.NewProc("SetProcessDpiAwarenessContext").Call(^uintptr(3)) // per monitor, version 2
	if name := filepath.Base(os.Args[0]); name == "polite.exe" || name == "stubborn.exe" {
		showWindow(name == "stubborn.exe", func(uintptr) {})
		return
	}
	switch name := filepath.Base(os.Args[0]); name {
	case steamHelper: // Big Picture, in a language that translates its name
		showUnseen("Steam Geniş Ekran Modu")
	case "game.exe", "player.exe":
		showUnseen(name)
	default:
		os.Exit(m.Run())
	}
}

// showUnseen shows a window that nobody sees, without taking the focus.
func showUnseen(title string) {
	showWindowAs(title, 0, false, func(handle uintptr) {
		_ = Fade(handle, 100)
		ShowBehind(handle)
	})
}

// showWindow shows an empty window until it closes.
func showWindow(stubborn bool, ready func(handle uintptr)) {
	showWindowAs("tivilauncher-test", wsVisible, stubborn, ready)
}

func showWindowAs(name string, visible uintptr, stubborn bool, ready func(handle uintptr)) {
	runtime.LockOSThread()
	class, _ := windows.UTF16PtrFromString("tivilauncher-test")
	title, _ := windows.UTF16PtrFromString(name)
	wc := struct {
		size, style                        uint32
		proc                               uintptr
		classExtra, windowExtra            int32
		instance, icon, cursor, background uintptr
		menu, name                         *uint16
		smallIcon                          uintptr
	}{background: 6, name: class, proc: windows.NewCallback(func(w, message, a, b uintptr) uintptr {
		switch {
		case message == wmClose && stubborn:
			return 0
		case message == 0x0002: // WM_DESTROY
			_, _, _ = user32.NewProc("PostQuitMessage").Call(0)
			return 0
		}
		r, _, _ := procDefWindowProc.Call(w, message, a, b)
		return r
	})}
	wc.size = uint32(unsafe.Sizeof(wc))
	_, _, _ = user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	handle, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
		wsPopup|visible, 0, 0, 640, 360, 0, 0, 0, 0)
	ready(handle)
	var message [64]byte
	for {
		if r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&message)), 0, 0, 0); int32(r) <= 0 {
			return
		}
		_, _, _ = user32.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&message)))
	}
}

// above reports whether a comes before b in the order of the windows.
func above(a, b uintptr) bool {
	for _, w := range topLevelWindows() {
		if uintptr(w) == a || uintptr(w) == b {
			return uintptr(w) == a
		}
	}
	return false
}

// TestLive fills the screen with windows of its own for ten seconds:
//
//	$env:APPS_LIVE = "1"; go test -v -run Live ./internal/apps
func TestLive(t *testing.T) {
	if os.Getenv("APPS_LIVE") == "" {
		t.Skip("set APPS_LIVE to run it")
	}
	dir := t.TempDir()
	list := []config.App{{ID: "polite"}, {ID: "stubborn"}}
	for i := range list {
		list[i].Exe = filepath.Join(dir, list[i].ID+".exe")
		copyProgram(t, list[i].Exe)
	}
	closed := make(chan string, 9)
	m := NewManager(list, slog.New(slog.NewTextHandler(t.Output(), nil)), func() {}, func(id string, _ bool) { closed <- id })
	defer m.Close("stubborn")
	defer m.Close("polite")
	open := func(id string) uintptr {
		t.Helper()
		if err := m.Open(id); err != nil {
			t.Fatal(err)
		}
		if !wait(func() bool { return m.Active() == id }, 5*time.Second) {
			t.Fatalf("%s: %+v", id, m.States())
		}
		time.Sleep(300 * time.Millisecond)
		return m.Window(id)
	}
	place := func(id string, p Place) {
		t.Helper()
		front := windows.GetForegroundWindow()
		if err := m.Place(id, p); err != nil {
			t.Error(err)
		}
		screen, _ := screenOf(m.Window(id))
		if want, _ := inPlace(screen, p); rect(m.Window(id)) != want || Topmost(m.Window(id)) != (p != Full) {
			t.Errorf("%s: at %v instead of %v, topmost %v", p, rect(m.Window(id)), want, Topmost(m.Window(id)))
		}
		if windows.GetForegroundWindow() != front {
			t.Errorf("%s: the focus moved", p)
		}
	}

	polite, stubborn := open("polite"), open("stubborn")
	place("polite", Full)
	if !above(polite, stubborn) {
		t.Error("full screen, but behind the other")
	}
	place("polite", TopLeft)
	place("polite", Full) // from a corner
	if !above(polite, stubborn) {
		t.Error("back in full screen, but behind the other")
	}
	place("stubborn", Full)
	for _, p := range []Place{TopLeft, TopRight, BottomLeft, BottomRight} {
		place("polite", p)
	}
	if !above(polite, stubborn) {
		t.Error("the corner is hidden")
	}

	layered := func() bool {
		style, _, _ := procGetWindowLong.Call(polite, gwlExStyle)
		return style&wsExLayered != 0
	}
	for _, transparency := range []int{40, 60, 0, 0} {
		if err := Fade(polite, transparency); err != nil || layered() != (transparency > 0) {
			t.Errorf("transparency %d: layered %v, %v", transparency, layered(), err)
		}
	}
	SetTransparency(polite, 30)
	if got := Transparency(polite); got != 30 || Transparency(stubborn) != 0 {
		t.Errorf("told %d", got)
	}

	hosts := make(chan uintptr)
	go showWindow(false, func(handle uintptr) { hosts <- handle })
	host := <-hosts
	if err := Overlay(host); err != nil {
		t.Error(err)
	}
	if err := Raise(host); err != nil {
		t.Error(err)
	}
	if !above(host, polite) || !Topmost(host) || uintptr(windows.GetForegroundWindow()) != host {
		t.Error("the overlay is not in front")
	}
	if err := OnTop(polite); err != nil || !above(polite, host) {
		t.Errorf("the corner is behind the overlay: %v", err)
	}
	previews := NewPreviews(func() uintptr { return host })
	for range 2 {
		previews.Show([]Preview{{polite, 0.1, 0.1, 0.3, 0.3}, {stubborn, 0.5, 0.1, 0.3, 0.3}, {1, 0, 0, 1, 1}})
		if len(previews.thumbs) != 2 {
			t.Errorf("%d previews", len(previews.thumbs))
		}
	}
	time.Sleep(500 * time.Millisecond)
	previews.Clear()
	if len(previews.thumbs) != 0 {
		t.Error("previews left")
	}
	// As the launcher does to change the main application.
	place("stubborn", TopLeft)
	place("polite", Full)
	if err := Focus(polite); err != nil {
		t.Error(err)
	}
	if err := Lower(host); err != nil {
		t.Error(err)
	}
	if Topmost(host) || !above(stubborn, polite) || !above(polite, host) || uintptr(windows.GetForegroundWindow()) != polite {
		t.Error("wrong order after lowering the overlay")
	}

	start := time.Now()
	m.Close("polite")
	if took := time.Since(start); took > time.Second {
		t.Errorf("the polite one took %v", took)
	}
	m.Close("stubborn")
	if took := time.Since(start); took < closeTimeout || m.Window("stubborn") != 0 {
		t.Errorf("the stubborn one took %v", took)
	}
	if a, b := <-closed, <-closed; a != "polite" || b != "stubborn" {
		t.Errorf("closed %s, %s", a, b)
	}
	for _, app := range list { // started by somebody else
		other := exec.Command(app.Exe)
		if err := other.Start(); err != nil {
			t.Fatal(err)
		}
		if !wait(func() bool { return m.Window(app.ID) != 0 }, 5*time.Second) {
			t.Fatal("no window")
		}
		m.Close(app.ID)
		if m.Window(app.ID) != 0 {
			t.Errorf("%s is still there", app.ID)
		}
		_ = other.Wait()
	}
	_, _, _ = procPostMessage.Call(host, wmClose, 0, 0)
}

func copyProgram(t *testing.T, to string) {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(to)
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
