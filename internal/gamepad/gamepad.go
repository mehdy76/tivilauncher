// Package gamepad turns what Xbox controllers report into the presses, repeats
// and releases of a remote: all of them act as one.
//
// The Guide button is missing: XInput does not report it, short of calling it
// by an ordinal Microsoft does not document. Linux does; it is left out there too.
package gamepad

import "time"

// Button is what a press means, whichever part of the controller made it.
type Button uint8

const (
	None Button = iota // for Connected and Disconnected
	Up                 // the directional pad or the left stick
	Down
	Left
	Right
	A
	B
	X
	Y
	LB
	RB
	LT
	RT
	Menu
	View
	ScrollUp // the right stick
	ScrollDown
	ScrollLeft
	ScrollRight

	buttonCount
)

var buttonNames = [buttonCount]string{"None", "Up", "Down", "Left", "Right",
	"A", "B", "X", "Y", "LB", "RB", "LT", "RT", "Menu", "View",
	"ScrollUp", "ScrollDown", "ScrollLeft", "ScrollRight"}

func (b Button) String() string {
	if b >= buttonCount {
		return "?"
	}
	return buttonNames[b]
}

// Kind tells what happened.
type Kind uint8

const (
	Press        Kind = iota
	Repeat            // a direction or a trigger still held
	Release           // also sent by Pause and when the controller goes
	Connected         // one controller more
	Disconnected      // one controller less
)

var kindNames = [...]string{"Press", "Repeat", "Release", "Connected", "Disconnected"}

func (k Kind) String() string {
	if int(k) >= len(kindNames) {
		return "?"
	}
	return kindNames[k]
}

// Event is a change of the controllers taken together.
type Event struct {
	Kind        Kind
	Button      Button // None for Connected and Disconnected
	Controllers int    // how many are connected once it happened
}

const (
	slots = 4 // XInput has no more

	repeatDelay    = 400 * time.Millisecond
	repeatInterval = 120 * time.Millisecond
	// The right stick goes through long lists: faster than the pad.
	scrollDelay    = 250 * time.Millisecond
	scrollInterval = 60 * time.Millisecond
	// A trigger jumps a page at a time.
	pageInterval = 250 * time.Millisecond
	// pollInterval is about 60 times a second, short enough to miss no tap.
	pollInterval = 16 * time.Millisecond
	// probeInterval spaces the looks at empty slots, which XInput is slow at.
	probeInterval = 2500 * time.Millisecond

	// A stick or a trigger is pressed past the first value and only released
	// below the second, so that one resting near a limit does not chatter.
	stickPress     = 16384
	stickRelease   = 11500
	triggerPress   = 64
	triggerRelease = 30
	// stickTurn is how far the other axis must lead for a held direction to
	// give way to it: a stick held diagonally does not alternate.
	stickTurn = 4000
)

// pace is how a button held repeats.
type pace struct{ delay, interval time.Duration }

// paces are those of the buttons that repeat.
var paces = map[Button]pace{
	Up: {repeatDelay, repeatInterval}, Down: {repeatDelay, repeatInterval},
	Left: {repeatDelay, repeatInterval}, Right: {repeatDelay, repeatInterval},
	X:  {repeatDelay, repeatInterval}, // erases
	LT: {repeatDelay, pageInterval}, RT: {repeatDelay, pageInterval},
	ScrollUp: {scrollDelay, scrollInterval}, ScrollDown: {scrollDelay, scrollInterval},
	ScrollLeft: {scrollDelay, scrollInterval}, ScrollRight: {scrollDelay, scrollInterval},
}

// Bits of XINPUT_GAMEPAD.wButtons.
const (
	padUp    = 0x0001
	padDown  = 0x0002
	padLeft  = 0x0004
	padRight = 0x0008
	padStart = 0x0010
	padBack  = 0x0020
	padLB    = 0x0100
	padRB    = 0x0200
	padA     = 0x1000
	padB     = 0x2000
	padX     = 0x4000
	padY     = 0x8000
)

// state is what a controller reports: XINPUT_STATE, field for field.
type state struct {
	packet       uint32 // changes whenever the rest does
	buttons      uint16
	leftTrigger  uint8
	rightTrigger uint8
	leftX        int16
	leftY        int16 // positive is up
	rightX       int16
	rightY       int16
}

// source reads the controller of a slot, and reports false if there is none.
type source func(slot int) (state, bool)

// set holds one bit for each Button, plus the directions of the left stick
// apart from those of the pad.
type set uint64

const (
	stickShift     = 32
	directions set = 1<<Up | 1<<Down | 1<<Left | 1<<Right
	scrolls    set = 1<<ScrollUp | 1<<ScrollDown | 1<<ScrollLeft | 1<<ScrollRight
	stickBits      = directions << stickShift
)

var digital = [...]struct {
	mask   uint16
	button Button
}{
	{padUp, Up}, {padDown, Down}, {padLeft, Left}, {padRight, Right},
	{padA, A}, {padB, B}, {padX, X}, {padY, Y},
	{padLB, LB}, {padRB, RB}, {padStart, Menu}, {padBack, View},
}

type controller struct {
	connected bool
	read      bool // since it connected, or since a pause
	packet    uint32
	stick     Button // direction of the left stick, None at rest
	scroll    Button // the same for the right one, as Up to Right
	lt, rt    bool
	arrow     Button // direction of the pad
	blocked   set    // held when first read: ignored until released
	held      set    // what counts
}

// update takes a new report in.
func (c *controller) update(s state) {
	if c.read && s.packet == c.packet {
		return
	}
	c.packet = s.packet
	c.stick = stickDirection(c.stick, int(s.leftX), int(s.leftY))
	c.scroll = stickDirection(c.scroll, int(s.rightX), int(s.rightY))
	c.lt = pulled(c.lt, s.leftTrigger)
	c.rt = pulled(c.rt, s.rightTrigger)

	var raw set
	for _, d := range digital {
		if s.buttons&d.mask != 0 {
			raw |= 1 << d.button
		}
	}
	if c.lt {
		raw |= 1 << LT
	}
	if c.rt {
		raw |= 1 << RT
	}
	if c.stick != None {
		raw |= 1 << c.stick << stickShift
	}

	if c.scroll != None {
		raw |= 1 << (c.scroll - Up + ScrollUp)
	}

	if !c.read {
		c.read, c.blocked = true, raw
	}
	// A blocked stick has to come back to rest, not merely change direction.
	for _, stick := range [...]set{stickBits, scrolls} {
		if c.blocked&stick != 0 {
			c.blocked |= raw & stick
		}
	}
	c.blocked &= raw
	visible := raw &^ c.blocked

	// One direction at a time, the pad before the stick.
	c.arrow = padDirection(c.arrow, visible&directions)
	direction := c.arrow
	if direction == None && visible&stickBits != 0 {
		direction = c.stick
	}
	c.held = visible &^ (directions | stickBits)
	if direction != None {
		c.held |= 1 << direction
	}
}

// padDirection keeps the current direction of the pad through a diagonal, and
// prefers the vertical one when both come at once.
func padDirection(current Button, pressed set) Button {
	if current != None && pressed&(1<<current) != 0 {
		return current
	}
	for b := Up; b <= Right; b++ {
		if pressed&(1<<b) != 0 {
			return b
		}
	}
	return None
}

// stickDirection follows the dominant axis only.
func stickDirection(current Button, x, y int) Button {
	along := [...]int{Up: y, Down: -y, Left: -x, Right: x}
	best := Up
	for b := Down; b <= Right; b++ {
		if along[b] > along[best] {
			best = b
		}
	}
	if current != None && along[current] >= stickRelease {
		if along[best] >= stickPress && along[best] >= along[current]+stickTurn {
			return best
		}
		return current
	}
	if along[best] >= stickPress {
		return best
	}
	return None
}

func pulled(was bool, value uint8) bool {
	if was {
		return value > triggerRelease
	}
	return value >= triggerPress
}

// machine holds everything but the calls to the system and the waiting. Its times
// are on any clock that only goes forward.
type machine struct {
	read        source
	controllers [slots]controller
	count       int
	held        set // of all the controllers together
	repeatAt    [buttonCount]time.Duration
	probeAt     time.Duration
}

// poll reads the controllers and returns what changed.
func (m *machine) poll(now time.Duration) []Event {
	var events []Event
	probe := now >= m.probeAt
	if probe {
		m.probeAt = now + probeInterval
	}
	var held set
	for slot := range m.controllers {
		c := &m.controllers[slot]
		if !c.connected && !probe {
			continue
		}
		s, ok := m.read(slot)
		if !ok {
			if c.connected {
				*c = controller{}
				m.count--
				events = append(events, Event{Kind: Disconnected, Controllers: m.count})
			}
			continue
		}
		if !c.connected {
			c.connected = true
			m.count++
			events = append(events, Event{Kind: Connected, Controllers: m.count})
		}
		c.update(s)
		held |= c.held
	}
	events = m.change(events, held, now)
	for b := Up; b < buttonCount; b++ {
		pace, repeats := paces[b]
		if repeats && m.held&(1<<b) != 0 && now >= m.repeatAt[b] {
			events = append(events, Event{Repeat, b, m.count})
			m.repeatAt[b] += pace.interval
			// After a stall, carry on at the usual pace rather than catch up.
			if m.repeatAt[b] <= now {
				m.repeatAt[b] = now + pace.interval
			}
		}
	}
	return events
}

// change appends the releases, then the presses, which lead to held.
func (m *machine) change(events []Event, held set, now time.Duration) []Event {
	for b := Up; b < buttonCount; b++ {
		if m.held&^held&(1<<b) != 0 {
			events = append(events, Event{Release, b, m.count})
		}
	}
	for b := Up; b < buttonCount; b++ {
		if held&^m.held&(1<<b) != 0 {
			events = append(events, Event{Press, b, m.count})
			m.repeatAt[b] = now + paces[b].delay
		}
	}
	m.held = held
	return events
}

// suspend releases everything and forgets what was read. The next poll looks at
// every slot, and ignores what is held by then until it is released.
func (m *machine) suspend() []Event {
	for slot := range m.controllers {
		m.controllers[slot] = controller{connected: m.controllers[slot].connected}
	}
	m.probeAt = 0
	return m.change(nil, 0, 0)
}

// wait tells how long after now the next poll is due.
func (m *machine) wait(now time.Duration) time.Duration {
	if m.count > 0 {
		return pollInterval
	}
	return max(m.probeAt-now, pollInterval)
}
