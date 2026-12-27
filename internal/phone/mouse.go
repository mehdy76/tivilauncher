package phone

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Mouse is one thing that the touch surface of a phone does with the mouse.
type Mouse struct {
	X, Y int // a move, in the pixels of a mouse
	// Wheel turns up when positive, Tilt to the right: 120 is a notch.
	Wheel, Tilt int
	Button      string // "left" or "right" goes down or up, "" for none
	Down        bool
}

const (
	maxMove    = 2000
	maxWheel   = 1200
	maxGesture = 128 // bytes
)

// holdSilence is how long a button stays down without a word of the phone, which
// repeats it while its finger is down.
var holdSilence = 2 * time.Second

// gesture is a message of the phone: a move, the wheel, a click or the left button held.
type gesture struct {
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Click string `json:"click"`
	Hold  *bool  `json:"hold"`
}

var errGesture = errors.New("not a gesture")

func parseGesture(data []byte) (gesture, error) {
	var g gesture
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&g); err != nil {
		return g, err
	}
	if _, err := d.Token(); err != io.EOF {
		return g, errGesture
	}
	within := func(value, bound int) bool { return value >= -bound && value <= bound }
	kinds := 0
	for _, is := range []bool{g.X != 0 || g.Y != 0, g.W != 0 || g.H != 0, g.Click != "", g.Hold != nil} {
		if is {
			kinds++
		}
	}
	if kinds != 1 || !within(g.X, maxMove) || !within(g.Y, maxMove) || !within(g.W, maxWheel) || !within(g.H, maxWheel) ||
		g.Click != "" && g.Click != "left" && g.Click != "right" {
		return g, errGesture
	}
	return g, nil
}

// hand is the mouse of one phone, which lets go of what it holds.
type hand struct {
	do      func(Mouse) error
	mu      sync.Mutex
	held    bool
	gone    bool
	silence *time.Timer
}

func (h *hand) apply(g gesture) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case g.Hold != nil:
		return h.hold(*g.Hold)
	case g.Click != "":
		if g.Click == "left" && h.held {
			return nil // it is down already
		}
		if err := h.do(Mouse{Button: g.Click, Down: true}); err != nil {
			return err
		}
		return h.do(Mouse{Button: g.Click})
	}
	return h.do(Mouse{X: g.X, Y: g.Y, Wheel: g.W, Tilt: g.H})
}

// hold needs h.mu.
func (h *hand) hold(down bool) error {
	if h.silence != nil {
		h.silence.Stop()
	}
	if down && !h.gone {
		h.silence = time.AfterFunc(holdSilence, h.release)
	}
	if down == h.held {
		return nil
	}
	if err := h.do(Mouse{Button: "left", Down: down}); err != nil {
		return err
	}
	h.held = down
	return nil
}

func (h *hand) release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	_ = h.hold(false)
}

func (h *hand) leave() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gone = true
	_ = h.hold(false)
}

// mouse takes the gestures of a phone, in order, until it leaves. Nothing of them
// is logged.
func (s *Service) mouse(w http.ResponseWriter, r *http.Request) {
	// Accept refuses another origin.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(maxGesture)
	h := &hand{do: s.host.Mouse}
	defer h.leave()
	for {
		kind, data, err := conn.Read(context.Background())
		// The phone may be forgotten meanwhile.
		if err != nil || kind != websocket.MessageText || !s.allowed(r) {
			return
		}
		g, err := parseGesture(data)
		if err != nil {
			return
		}
		// Refused for now, as while the launcher updates: the next one may pass.
		_ = h.apply(g)
	}
}
