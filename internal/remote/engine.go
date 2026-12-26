package remote

import "time"

// Config tunes an Engine. A zero duration disables repeat (RepeatDelay or
// RepeatInterval), forced release (MaxHold) and holds (HoldDelay).
//
// A button of HoldKeys sends nothing when pressed: released before HoldDelay it
// sends its Mapping key, down and up at once; held longer it sends its hold key,
// until released.
type Config struct {
	Handle         uint16 // attribute handle to listen to, 0 accepts any
	Mapping        map[Button]Key
	HoldKeys       map[Button]Key
	HoldDelay      time.Duration
	RepeatDelay    time.Duration
	RepeatInterval time.Duration
	MaxHold        time.Duration // forced release, in case the release report is lost
	GhostTolerance time.Duration // slack around a press when matching a ghost key
	GhostTimeout   time.Duration // how long a ghost key waits for its report
}

// DefaultConfig returns the settings for the Xiaomi 2717:32B2 remote.
// Mic is a key that no real keyboard has: only the launcher listens to it.
func DefaultConfig() Config {
	return Config{
		Handle: 0x0030,
		Mapping: map[Button]Key{
			ButtonOK:         KeyEnter,
			ButtonBack:       KeyEscape,
			ButtonHome:       KeyF24,
			ButtonPower:      KeyF23,
			ButtonMic:        KeyF21,
			ButtonRight:      KeyRight,
			ButtonLeft:       KeyLeft,
			ButtonDown:       KeyDown,
			ButtonUp:         KeyUp,
			ButtonVolumeUp:   KeyVolumeUp,
			ButtonVolumeDown: KeyVolumeDown,
		},
		HoldKeys:       map[Button]Key{ButtonHome: KeyF20},
		HoldDelay:      500 * time.Millisecond,
		RepeatDelay:    400 * time.Millisecond,
		RepeatInterval: 90 * time.Millisecond,
		MaxHold:        15 * time.Second,
		GhostTolerance: 80 * time.Millisecond,
		GhostTimeout:   300 * time.Millisecond,
	}
}

// Action is a keystroke the caller must inject.
type Action struct {
	Button Button // ButtonNone for a replayed physical key
	Key    Key
	Down   bool
	Repeat bool
}

// GhostKey is a non-injected keystroke swallowed by the keyboard hook. It is
// either a ghost of the remote or a key typed on a real keyboard.
type GhostKey struct {
	Key  Key
	Down bool
}

// Stats counts what the engine did. The first two count key-downs.
type Stats struct {
	GhostsSuppressed int
	KeysReplayed     int
	ForcedReleases   int
}

// ghostSources lists the keys the Windows driver wrongly emits, and the button
// that causes each of them.
var ghostSources = [...]struct {
	key    Key
	button Button
}{
	{KeyRight, ButtonOK},
	{KeyF22, ButtonHome},
	{KeyApps, ButtonMic},
}

const (
	// A ghost is handled within a few hundred milliseconds of its press, so
	// only the latest presses can still be needed.
	historySize = 4
	// Bounds the queue; far more than can be typed within GhostTimeout.
	maxPending = 8
	// A press delivered after its HoldDelay leaves this long for its release,
	// likely queued behind it, to show that it was a tap.
	lateGrace = 30 * time.Millisecond
)

// interval is the time a button was held.
type interval struct {
	from, to time.Duration
	open     bool // still held, so "to" is not known yet
}

// stroke is a swallowed key press whose origin is still unknown.
type stroke struct {
	at      time.Duration
	repeats int
	up      bool // the key-up was received too
}

type ghostState struct {
	history  [historySize]interval // newest last
	presses  int                   // used entries of history
	pending  []stroke              // oldest first; only the last one may lack its key-up
	down     bool                  // replayed as physical and still held
	dropping bool                  // suppressed and still held
}

// Engine turns reports and swallowed keys into keystrokes to inject. It is not
// safe for concurrent use: a single goroutine must own it.
//
// Ghost matching, MaxHold and holds use the time events happened; key repeat is
// timed from the moment the key-down was returned, so a late report cannot cause an
// early repeat.
type Engine struct {
	cfg      Config
	keys     [buttonCount]Key
	holdKeys [buttonCount]Key

	held      Button
	sent      Key           // injected and still down for held, KeyNone if none
	undecided bool          // held may still be a tap or a hold
	holdAt    time.Duration // a release from then on is a hold, by event time
	decideAt  time.Duration // when to send the hold key, by the clock
	repeatAt  time.Duration
	expireAt  time.Duration

	ghosts [len(ghostSources)]ghostState
	stats  Stats
}

// NewEngine returns an idle engine. The maps are copied.
func NewEngine(cfg Config) *Engine {
	e := &Engine{cfg: cfg}
	for b, k := range cfg.Mapping {
		if b > ButtonNone && b < buttonCount {
			e.keys[b] = k
		}
	}
	for b, k := range cfg.HoldKeys {
		if b > ButtonNone && b < buttonCount && cfg.HoldDelay > 0 {
			e.holdKeys[b] = k
		}
	}
	e.cfg.Mapping, e.cfg.HoldKeys = nil, nil
	return e
}

// Stats returns the counters accumulated so far.
func (e *Engine) Stats() Stats { return e.stats }

// HandleReport processes a remote report that happened at "at".
func (e *Engine) HandleReport(r Report, at, now time.Duration) []Action {
	listened := e.cfg.Handle == 0 || r.Handle == e.cfg.Handle
	var actions []Action
	// A tap reported late must not be taken for a hold by the work due now.
	if listened && e.undecided && r.Button < buttonCount && r.Button != e.held && at < e.holdAt {
		actions = e.release(at, actions)
	}
	actions = e.runDue(now, actions)
	if !listened {
		return actions
	}
	switch {
	case r.Button >= buttonCount || r.Button == e.held:
		// Unknown button, duplicate press or stray release.
	case r.Button == ButtonNone:
		actions = e.release(at, actions)
	default:
		actions = e.release(at, actions)
		actions = e.press(r.Button, at, now, actions)
	}
	return e.runDue(now, actions)
}

// HandleGhost processes a swallowed keystroke that happened at "at". Keys other
// than the known ghost keys are passed through untracked.
func (e *Engine) HandleGhost(g GhostKey, at, now time.Duration) []Action {
	actions := e.runDue(now, nil)
	slot := -1
	for i, source := range ghostSources {
		if source.key == g.Key {
			slot = i
		}
	}
	switch {
	case slot < 0:
		actions = e.replay(g.Key, g.Down, false, actions)
	case g.Down:
		actions = e.ghostDown(slot, at, actions)
	default:
		actions = e.ghostUp(slot, actions)
	}
	return e.runDue(now, actions)
}

// Tick performs the work due at now.
func (e *Engine) Tick(now time.Duration) []Action {
	return e.runDue(now, nil)
}

// NextDeadline returns the earliest time Tick has something to do.
func (e *Engine) NextDeadline() (time.Duration, bool) {
	var next time.Duration
	found := false
	earliest := func(t time.Duration) {
		if !found || t < next {
			next, found = t, true
		}
	}
	if e.held != ButtonNone {
		if e.undecided {
			earliest(e.decideAt)
		}
		if e.repeating() {
			earliest(e.repeatAt)
		}
		if e.cfg.MaxHold > 0 {
			earliest(e.expireAt)
		}
	}
	if slot := e.oldestPending(); slot >= 0 {
		earliest(e.ghosts[slot].pending[0].at + e.cfg.GhostTimeout)
	}
	return next, found
}

// ReleaseAll releases the held button, replays the pending keys and leaves no
// injected key down. It is meant for shutdown and also forgets past presses. A
// button still undecided sends nothing.
func (e *Engine) ReleaseAll() []Action {
	// The release time is irrelevant: the history is discarded below.
	e.undecided = false
	actions := e.release(0, nil)
	for slot := e.oldestPending(); slot >= 0; slot = e.oldestPending() {
		actions = e.replayOldest(slot, actions)
	}
	for i := range e.ghosts {
		if e.ghosts[i].down {
			actions = append(actions, Action{Key: ghostSources[i].key})
		}
		e.ghosts[i] = ghostState{}
	}
	return actions
}

func (e *Engine) repeating() bool {
	return e.held.repeats() && e.sent != 0 && e.holdKeys[e.held] == 0 &&
		e.cfg.RepeatDelay > 0 && e.cfg.RepeatInterval > 0
}

func (e *Engine) runDue(now time.Duration, actions []Action) []Action {
	if e.held != ButtonNone {
		switch {
		case e.cfg.MaxHold > 0 && now >= e.expireAt:
			e.undecided = false // no tap for a release that never came
			actions = e.release(e.expireAt, actions)
			e.stats.ForcedReleases++
		case e.undecided && now >= e.decideAt:
			e.undecided, e.sent = false, e.holdKeys[e.held]
			actions = append(actions, Action{Button: e.held, Key: e.sent, Down: true})
		case e.repeating() && now >= e.repeatAt:
			actions = append(actions, Action{Button: e.held, Key: e.sent, Down: true, Repeat: true})
			// Scheduled from now so that a late tick does not cause a burst.
			e.repeatAt = now + e.cfg.RepeatInterval
		}
	}
	for slot := e.oldestPending(); slot >= 0; slot = e.oldestPending() {
		if now < e.ghosts[slot].pending[0].at+e.cfg.GhostTimeout {
			break
		}
		actions = e.replayOldest(slot, actions)
	}
	return actions
}

// press records the button even when it is unmapped, for ghost matching.
func (e *Engine) press(b Button, at, now time.Duration, actions []Action) []Action {
	e.held = b
	e.repeatAt = now + e.cfg.RepeatDelay
	e.expireAt = at + e.cfg.MaxHold
	if e.holdKeys[b] != 0 {
		e.undecided = true
		e.holdAt = at + e.cfg.HoldDelay
		e.decideAt = max(e.holdAt, now+lateGrace)
	} else if key := e.keys[b]; key != 0 {
		e.sent = key
		actions = append(actions, Action{Button: b, Key: key, Down: true})
	}
	for i, source := range ghostSources {
		if source.button == b {
			e.ghosts[i].addPress(at)
			e.dropMatching(i)
		}
	}
	return actions
}

// release does nothing when no button is held.
func (e *Engine) release(at time.Duration, actions []Action) []Action {
	if e.held == ButtonNone {
		return actions
	}
	if e.undecided {
		// Both transitions at once: the event times tell which key it was.
		key := e.keys[e.held]
		if at >= e.holdAt {
			key = e.holdKeys[e.held]
		}
		if key != 0 {
			actions = append(actions, Action{Button: e.held, Key: key, Down: true}, Action{Button: e.held, Key: key})
		}
		e.undecided = false
	} else if e.sent != 0 {
		actions = append(actions, Action{Button: e.held, Key: e.sent})
		e.sent = KeyNone
	}
	for i, source := range ghostSources {
		if g := &e.ghosts[i]; source.button == e.held && g.presses > 0 {
			last := &g.history[g.presses-1]
			last.to, last.open = at, false
		}
	}
	e.held = ButtonNone
	return actions
}

func (g *ghostState) addPress(at time.Duration) {
	if g.presses == historySize {
		copy(g.history[:], g.history[1:])
		g.presses--
	}
	g.history[g.presses] = interval{from: at, open: true}
	g.presses++
}

func (e *Engine) matches(g *ghostState, at time.Duration) bool {
	for _, p := range g.history[:g.presses] {
		if at >= p.from-e.cfg.GhostTolerance && (p.open || at <= p.to+e.cfg.GhostTolerance) {
			return true
		}
	}
	return false
}

// dropMatching discards the pending strokes that a new report explains.
func (e *Engine) dropMatching(slot int) {
	g := &e.ghosts[slot]
	kept := g.pending[:0]
	for _, s := range g.pending {
		if !e.matches(g, s.at) {
			kept = append(kept, s)
			continue
		}
		e.stats.GhostsSuppressed += 1 + s.repeats
		if !s.up {
			g.dropping = true
		}
	}
	g.pending = kept
}

// unfinished returns the pending stroke still waiting for its key-up, if any.
func (g *ghostState) unfinished() *stroke {
	if n := len(g.pending); n > 0 && !g.pending[n-1].up {
		return &g.pending[n-1]
	}
	return nil
}

func (e *Engine) ghostDown(slot int, at time.Duration, actions []Action) []Action {
	g := &e.ghosts[slot]
	switch s := g.unfinished(); {
	case g.down:
		actions = e.replay(ghostSources[slot].key, true, true, actions)
	case g.dropping:
		e.stats.GhostsSuppressed++
	case s != nil:
		s.repeats++
	case e.matches(g, at):
		g.dropping = true
		e.stats.GhostsSuppressed++
	default:
		if len(g.pending) == maxPending {
			actions = e.replayOldest(slot, actions)
		}
		g.pending = append(g.pending, stroke{at: at})
	}
	return actions
}

func (e *Engine) ghostUp(slot int, actions []Action) []Action {
	g := &e.ghosts[slot]
	switch s := g.unfinished(); {
	case g.dropping:
		g.dropping = false
	case s != nil:
		s.up = true
	default:
		// Held physical key, or unknown key-down: releasing is always safe.
		g.down = false
		actions = e.replay(ghostSources[slot].key, false, false, actions)
	}
	return actions
}

func (e *Engine) replay(key Key, down, repeat bool, actions []Action) []Action {
	if down {
		e.stats.KeysReplayed++
	}
	return append(actions, Action{Key: key, Down: down, Repeat: repeat})
}

// oldestPending returns the slot whose first pending stroke is the oldest, or -1.
func (e *Engine) oldestPending() int {
	slot := -1
	for i := range e.ghosts {
		p := e.ghosts[i].pending
		if len(p) > 0 && (slot < 0 || p[0].at < e.ghosts[slot].pending[0].at) {
			slot = i
		}
	}
	return slot
}

func (e *Engine) replayOldest(slot int, actions []Action) []Action {
	g := &e.ghosts[slot]
	s := g.pending[0]
	g.pending = g.pending[:copy(g.pending, g.pending[1:])]

	key := ghostSources[slot].key
	actions = e.replay(key, true, false, actions)
	for range s.repeats {
		actions = e.replay(key, true, true, actions)
	}
	if s.up {
		return e.replay(key, false, false, actions)
	}
	g.down = true
	return actions
}
