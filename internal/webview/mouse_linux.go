package webview

import (
	"sync"
	"time"

	"github.com/jezek/xgb/xproto"
)

// X gives the keys to the window under the mouse when it is a part of the one that has the
// keyboard: Chrome would get those of the remote. So a window that nobody sees covers it.
// The keys go through to ours, and what the mouse does goes on to the page from here.

const (
	doubleTime  = 500 * time.Millisecond
	doubleSpace = 6 // pixels
	wheelNotch  = 120
)

// mouse turns the events of the window above the page into those of the DevTools protocol.
type mouse struct {
	send func(asked params, done func())

	mu     sync.Mutex
	moving bool   // a move is on its way
	next   params // the last one meanwhile

	pressed      time.Time
	pressX       int16
	pressY       int16
	pressButton  xproto.Button
	clicks       int
	buttonsState int
}

var buttonNames = map[xproto.Button]struct {
	name string
	bit  int
}{1: {"left", 1}, 3: {"right", 2}, 8: {"back", 8}, 9: {"forward", 16}} // the middle one opens a window

var wheels = map[xproto.Button][2]int{4: {0, -wheelNotch}, 5: {0, wheelNotch}, 6: {-wheelNotch, 0}, 7: {wheelNotch, 0}}

func modifiers(state uint16) int {
	sum := 0
	for mask, bit := range map[uint16]int{xproto.ModMask1: 1, xproto.ModMaskControl: 2, xproto.ModMask4: 4, xproto.ModMaskShift: 8} {
		if state&mask != 0 {
			sum |= bit
		}
	}
	return sum
}

func (m *mouse) event(kind string, x, y int16, state uint16) params {
	return params{"type": kind, "x": x, "y": y, "modifiers": modifiers(state), "buttons": m.buttonsState}
}

// move sends one at a time: a page may be slower than a hand.
func (m *mouse) move(p params) {
	m.mu.Lock()
	if m.moving {
		m.next = p
		m.mu.Unlock()
		return
	}
	m.moving = true
	m.mu.Unlock()
	m.send(p, func() {
		m.mu.Lock()
		next := m.next
		m.next, m.moving = nil, false
		m.mu.Unlock()
		if next != nil {
			m.move(next)
		}
	})
}

// flush sends the move that waits, for a click to come where the mouse is.
func (m *mouse) flush() {
	m.mu.Lock()
	next := m.next
	m.next = nil
	m.mu.Unlock()
	if next != nil {
		m.send(next, func() {})
	}
}

func (m *mouse) moved(e xproto.MotionNotifyEvent) {
	m.move(m.event("mouseMoved", e.EventX, e.EventY, e.State))
}

func (m *mouse) press(e xproto.ButtonPressEvent) {
	m.flush()
	if by, ok := wheels[e.Detail]; ok {
		p := m.event("mouseWheel", e.EventX, e.EventY, e.State)
		p["deltaX"], p["deltaY"] = by[0], by[1]
		m.send(p, func() {})
		return
	}
	button, ok := buttonNames[e.Detail]
	if !ok {
		return
	}
	far := func(a, b int16) bool { return a-b > doubleSpace || b-a > doubleSpace }
	if m.pressButton != e.Detail || time.Since(m.pressed) > doubleTime || far(m.pressX, e.EventX) || far(m.pressY, e.EventY) {
		m.clicks = 0
	}
	m.clicks++
	m.pressed, m.pressX, m.pressY, m.pressButton = time.Now(), e.EventX, e.EventY, e.Detail
	m.buttonsState |= button.bit
	p := m.event("mousePressed", e.EventX, e.EventY, e.State)
	p["button"], p["clickCount"] = button.name, m.clicks
	m.send(p, func() {})
}

func (m *mouse) release(e xproto.ButtonReleaseEvent) {
	button, ok := buttonNames[e.Detail]
	if !ok {
		return
	}
	m.flush()
	m.buttonsState &^= button.bit
	p := m.event("mouseReleased", e.EventX, e.EventY, e.State)
	p["button"], p["clickCount"] = button.name, m.clicks
	m.send(p, func() {})
}

// coverPage makes the window that takes the mouse, above that of the browser.
func (g *guest) coverPage() error {
	id, err := xproto.NewWindowId(g.conn.Conn)
	if err != nil {
		return err
	}
	err = xproto.CreateWindowChecked(g.conn.Conn, 0, id, g.host, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly, 0, xproto.CwEventMask,
		[]uint32{xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease | xproto.EventMaskPointerMotion}).Check()
	if err == nil {
		g.cover = id
	}
	return err
}
