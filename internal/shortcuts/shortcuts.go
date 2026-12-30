// Package shortcuts gives to a keyboard and to a mouse the buttons that only the remote
// has, over any application of the TV, and hides the pointer that nobody moves. What is
// not the launcher, nor an application that it opened, keeps its keys.
package shortcuts

import (
	"sync"
	"time"
)

// Action is what a shortcut does.
type Action int

const (
	None Action = iota
	Home
	List // of the open applications
	Power
	Voice
	Back
)

// Front is what has the keyboard.
type Front int

const (
	Elsewhere Front = iota // Windows, or a program that the launcher did not open
	Ours                   // the launcher, or one of its players: nothing is typed there
	Typing                 // a line of the launcher is being filled
	App                    // an application, where the user may be typing
	Browser                // the same, whose side button of the mouse goes back by itself
	Game                   // letters and buttons are its own
)

// Virtual-key codes. Those of letters follow the letters, whatever the keyboard is.
const (
	vkHome        = 0x24
	vkBrowserHome = 0xAC
)

// letters begin the words of what they do, in French as in English when they can.
var letters = map[uint32]Action{'H': Home, 'A': List, 'M': Power, 'V': Voice}

// Buttons of the mouse, numbered after the keys of Windows.
const (
	middle = 0x04 // VK_MBUTTON
	side   = 0x05 // VK_XBUTTON1, the one of the thumb that goes back
)

const (
	// HoldTime is that of the remote.
	HoldTime = 500 * time.Millisecond
	// HideAfter is how long the pointer stays once at rest, as in Pointer.svelte.
	HideAfter = 3 * time.Second
)

// actionOf returns what a key or a button does: now for a short press, and held for a
// long one.
func actionOf(code uint32, front Front) (now, held Action) {
	if front == Elsewhere {
		return None, None
	}
	if action, ok := letters[code]; ok {
		switch front {
		case Ours:
			return action, None
		case App, Browser:
			return None, action // short, it is a letter
		}
		return None, None
	}
	switch {
	case code == vkBrowserHome, code == vkHome && front == Game, code == middle && front != Game:
		return Home, List
	case code == side && front != Game && front != Browser:
		return Back, None
	}
	return None, None
}

// stroke is a key that goes down or up.
type stroke struct {
	code, scan uint32
	extended   bool
	down       bool
}

// press is a key that is down, and that the others did not see.
type press struct {
	key   stroke
	timer *time.Timer // until it is held
	short Action      // when it goes up before that
	typed bool        // when it goes up before that, it is given back
	relay bool        // what it does goes through give, to stay behind what was given back
}

// presses turns keys that go down and up into actions. A key taken when it went down is
// taken until it is up, whatever has the keyboard by then.
type presses struct {
	do   func(Action)
	give func(...stroke) // to the application, in order; it must not wait for the caller

	mu   sync.Mutex
	down map[uint32]*press
}

func newPresses(do func(Action), give func(...stroke)) *presses {
	return &presses{do: do, give: give, down: make(map[uint32]*press)}
}

// key reports whether the key is taken, and must not go further.
func (p *presses) key(k stroke, front Front) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	was := p.down[k.code]
	if !k.down {
		if was == nil {
			return false
		}
		delete(p.down, k.code)
		switch {
		case was.relay:
			p.give(k)
		case was.timer != nil && was.timer.Stop():
			if was.typed {
				p.give(was.key, k)
			} else {
				go p.do(was.short)
			}
		}
		return true
	}
	if was != nil { // it repeats
		if was.relay {
			p.give(k)
		}
		return true
	}
	// Another key follows: the letters that wait were typed.
	waited := false
	for _, other := range p.down {
		if other.typed && other.timer.Stop() {
			up := other.key
			up.down = false
			p.give(other.key, up)
			waited = true
		}
	}
	now, held := actionOf(k.code, front)
	switch {
	case held != None && !waited:
		p.down[k.code] = &press{key: k, short: now, typed: now == None, timer: time.AfterFunc(HoldTime, func() { p.do(held) })}
	case now != None && !waited:
		p.down[k.code] = &press{key: k}
		go p.do(now)
	case waited:
		p.down[k.code] = &press{key: k, relay: true}
		p.give(k)
	default:
		return false
	}
	return true
}

// pointer tells whether the pointer should show.
type pointer struct {
	x, y  int32
	moved time.Time
}

func (p *pointer) shows(x, y int32, pressed bool, front Front, now time.Time) bool {
	if p.moved.IsZero() || x != p.x || y != p.y || pressed || front == Elsewhere {
		p.x, p.y, p.moved = x, y, now
	}
	return now.Sub(p.moved) < HideAfter
}
