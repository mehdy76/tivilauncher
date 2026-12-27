package main

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/gamepad"
)

func press(d *driver, buttons ...gamepad.Button) {
	for _, b := range buttons {
		d.controller(gamepad.Event{Kind: gamepad.Press, Button: b})
		d.controller(gamepad.Event{Kind: gamepad.Release, Button: b})
	}
}

func TestPadMenu(t *testing.T) {
	for _, b := range []gamepad.Button{gamepad.Y, gamepad.Menu} {
		d, _ := newTestDriver(t)
		if press(d, b); d.scene.Show != showMenu {
			t.Errorf("%v shows %q", b, d.scene.Show)
		}
		if press(d, b); d.scene.Show != showNothing {
			t.Errorf("%v again shows %q", b, d.scene.Show)
		}
	}
	// With View, they are for the launcher.
	d, p := newTestDriver(t)
	d.controller(gamepad.Event{Kind: gamepad.Press, Button: gamepad.View})
	press(d, gamepad.Menu, gamepad.Up, gamepad.Down)
	d.controller(gamepad.Event{Kind: gamepad.Release, Button: gamepad.View})
	d.controller(gamepad.Event{Kind: gamepad.Press, Button: gamepad.Menu})
	press(d, gamepad.View)
	d.controller(gamepad.Event{Kind: gamepad.Release, Button: gamepad.Menu})
	if d.scene.Show != showNothing || len(p.calls) != 0 {
		t.Errorf("shows %q, calls %q", d.scene.Show, p.calls)
	}
}

func TestPadHistory(t *testing.T) {
	d, p := newTestDriver(t)
	p.history = 1
	press(d, gamepad.LB, gamepad.LB, gamepad.RB)
	if p.closed || p.history != 0 {
		t.Errorf("closed %v, history %d", p.closed, p.history)
	}
}

func TestPadScrolls(t *testing.T) {
	const wheel = "Input.dispatchMouseEvent mouseWheel"
	d, p := newTestDriver(t)
	press(d, gamepad.RT, gamepad.ScrollDown, gamepad.X)
	if got := strings.Count(strings.Join(p.calls, "\n"), wheel); got != 2 {
		t.Errorf("the wheel turned %d times: %q", got, p.calls)
	}
	p.calls = nil
	d.fullScreen = true
	press(d, gamepad.RT, gamepad.LB)
	if slices.Contains(p.calls, wheel) {
		t.Error("a video that fills the screen does not scroll")
	}
	d.show(scene{Show: showKeyboard})
	press(d, gamepad.X, gamepad.RT)
	if len(d.overlay.keys) != 2 || d.overlay.keys[0].Key != keyErase || d.overlay.keys[1].Key != keyPageDown {
		t.Errorf("keys = %+v", d.overlay.keys)
	}
}

func TestPadEcho(t *testing.T) {
	var p pad
	now := time.Now()
	p.note(keyEnter, false, now)
	if !p.echoes(keyEnter, now.Add(time.Second)) || p.echoes(keyEscape, now) {
		t.Error("the key held is the only echo")
	}
	p.note(keyEnter, true, now)
	if !p.echoes(keyEnter, now.Add(echoTime/2)) || p.echoes(keyEnter, now.Add(echoTime)) {
		t.Error("an echo comes at once or never")
	}
}

func TestPadDevice(t *testing.T) {
	d, _ := newTestDriver(t)
	ask := func(query string) string {
		w := httptest.NewRecorder()
		d.overlay.ServeHTTP(w, httptest.NewRequest("GET", pathNext+query, nil))
		return w.Body.String()
	}
	press(d, gamepad.LT)
	if got := ask("?scene=0&key=0&device=remote"); !strings.Contains(got, `"device":"pad"`) {
		t.Error(got)
	}
	d.keysFrom(deviceKeyboard)
	if got := d.overlay.inUse(); got != devicePad {
		t.Errorf("a key alone changes nothing before it is known not to be an echo: %s", got)
	}
	d.remote("ArrowDown", false, false)
	if got := ask("?scene=0&key=0&device=pad"); !strings.Contains(got, `"device":"keyboard"`) {
		t.Error(got)
	}
	d.keysFrom(deviceRemote)
	if got := d.overlay.inUse(); got != deviceRemote {
		t.Error(got)
	}
}
