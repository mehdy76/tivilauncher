package webview

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jezek/xgb/xproto"
)

func spaced(values ...any) string { return strings.TrimSpace(fmt.Sprintln(values...)) }

func TestMouse(t *testing.T) {
	var sent []string
	var done []func()
	m := &mouse{send: func(p params, f func()) {
		sent = append(sent, spaced(p["type"], p["x"], p["button"], p["clickCount"], p["buttons"], p["deltaY"]))
		done = append(done, f)
	}}
	at := func(x int16) xproto.MotionNotifyEvent { return xproto.MotionNotifyEvent{EventX: x} }
	click := func(x int16, button xproto.Button) {
		m.press(xproto.ButtonPressEvent{Detail: button, EventX: x})
		m.release(xproto.ButtonReleaseEvent{Detail: button, EventX: x})
	}
	want := func(list ...string) {
		t.Helper()
		if !slices.Equal(sent, list) {
			t.Errorf("sent %q, want %q", sent, list)
		}
		sent = nil
	}
	const none = "<nil>"
	moved := func(x int) string { return spaced("mouseMoved", x, nil, nil, 0, nil) }
	m.moved(at(1))
	m.moved(at(2))
	m.moved(at(3))
	want(moved(1)) // the page is busy
	done[0]()
	want(moved(3)) // and only learns the last one
	m.moved(at(4))
	click(4, 1)
	click(5, 1)
	click(50, 1)
	want(moved(4), "mousePressed 4 left 1 1 "+none, "mouseReleased 4 left 1 0 "+none, "mousePressed 5 left 2 1 "+none,
		"mouseReleased 5 left 2 0 "+none, "mousePressed 50 left 1 1 "+none, "mouseReleased 50 left 1 0 "+none)
	click(9, 5)
	want(spaced("mouseWheel", 9, nil, nil, 0, 120))
	click(9, 2) // which would open a window
	want()
}
