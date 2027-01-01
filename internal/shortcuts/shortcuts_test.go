package shortcuts

import (
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestActionOf(t *testing.T) {
	for _, c := range []struct {
		code      uint32
		front     Front
		now, held Action
	}{
		{'H', Ours, Home, None},
		{'A', Ours, List, None},
		{'M', Ours, Power, None},
		{'V', Ours, Voice, None},
		{'B', Ours, None, None},
		{'H', Typing, None, None},
		{'H', App, None, Home},
		{'M', Browser, None, Power},
		{'A', Game, None, None},
		{'H', Elsewhere, None, None},
		{vkBrowserHome, Browser, Home, List},
		{vkHome, Game, Home, List},
		{vkHome, Typing, None, None},
		{vkHome, Browser, None, None},
		{middle, Typing, Home, List},
		{middle, Browser, Home, List},
		{middle, Game, None, None},
		{middle, Elsewhere, None, None},
		{side, App, Back, None},
		{side, Browser, None, None},
		{side, Game, None, None},
	} {
		if now, held := actionOf(c.code, c.front); now != c.now || held != c.held {
			t.Errorf("%#x, front %d: %d and %d", c.code, c.front, now, held)
		}
	}
}

func TestPresses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mu sync.Mutex
		var done []string
		names := map[Action]string{Home: "home", List: "list", Power: "power"}
		note := func(s string) { mu.Lock(); done = append(done, s); mu.Unlock() }
		p := newPresses(func(a Action) { note(names[a]) }, func(keys ...stroke) {
			for _, k := range keys {
				note(map[bool]string{true: "+", false: "-"}[k.down] + string(rune(k.code)))
			}
		})
		press := func(code uint32, down bool, front Front, taken bool) {
			t.Helper()
			if got := p.key(stroke{code: code, down: down}, front); got != taken {
				t.Errorf("%c %v: taken %v", code, down, got)
			}
			synctest.Wait()
		}
		check := func(what, want string) {
			t.Helper()
			synctest.Wait()
			mu.Lock()
			defer mu.Unlock()
			if got := strings.Join(done, " "); got != want {
				t.Errorf("%s: %q, want %q", what, got, want)
			}
			done = nil
		}
		press('H', true, Ours, true)
		press('H', true, Ours, true)
		press('H', false, Elsewhere, true)
		check("at once, and once though it repeats", "home")

		press('H', true, App, true)
		press('H', true, App, true)
		check("nothing yet", "")
		press('H', false, App, true)
		check("short, it is typed", "+H -H")

		press('M', true, App, true)
		time.Sleep(HoldTime)
		check("held", "power")
		press('M', true, Ours, true)
		press('M', false, Ours, true)
		check("still the same press", "")

		press('H', true, App, true)
		press('E', true, App, true)
		check("typed fast", "+H -H +E")
	})
}

func TestTypingFastKeepsTheOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var got strings.Builder
		p := newPresses(func(Action) { got.WriteString("!") }, func(keys ...stroke) {
			for _, k := range keys {
				if k.down {
					got.WriteRune(rune(k.code))
				}
			}
		})
		for i, code := range "HAMH" { // each goes down before the one before is up
			if !p.key(stroke{code: uint32(code), down: true}, App) {
				t.Errorf("%c went through", code)
			}
			if i > 0 {
				p.key(stroke{code: uint32("HAMH"[i-1])}, App)
			}
			time.Sleep(HoldTime / 5)
		}
		p.key(stroke{code: 'H'}, App)
		if got.String() != "HAMH" {
			t.Errorf("%q", got.String())
		}
	})
}

func TestButtonOfTheMouse(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		done := make(chan Action, 9)
		p := newPresses(func(a Action) { done <- a }, nil)
		p.key(stroke{code: middle, down: true}, App)
		p.key(stroke{code: middle}, App)
		if got := <-done; got != Home {
			t.Error("short", got)
		}
		p.key(stroke{code: middle, down: true}, App)
		time.Sleep(HoldTime)
		synctest.Wait() // for the timer, which ends at the same instant
		p.key(stroke{code: middle}, App)
		if got := <-done; got != List || len(done) > 0 {
			t.Error("held", got)
		}
	})
}

func TestPointer(t *testing.T) {
	var p pointer
	at := time.Unix(100, 0)
	after := func(d time.Duration, x int32, pressed bool, front Front, want bool) {
		t.Helper()
		at = at.Add(d)
		if got := p.shows(x, 0, pressed, front, at); got != want {
			t.Errorf("shows = %v", got)
		}
	}
	after(0, 1, false, Ours, true)
	after(HideAfter-1, 1, false, Ours, true)
	after(1, 1, false, Ours, false)
	after(time.Hour, 1, false, Ours, false)
	after(0, 2, false, Ours, true) // it moves
	after(HideAfter, 2, false, Ours, false)
	after(0, 2, true, Ours, true)
	after(HideAfter, 2, false, Elsewhere, true)
	after(time.Hour, 2, false, Elsewhere, true) // on the desktop, it stays
}
