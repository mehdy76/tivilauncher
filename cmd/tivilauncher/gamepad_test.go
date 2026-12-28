package main

import (
	"testing"
	"time"

	"tivilauncher/internal/gamepad"
)

func TestPadActions(t *testing.T) {
	var p pad
	for i, step := range []struct {
		kind   gamepad.Kind
		button gamepad.Button
		want   padAction
	}{
		{gamepad.Press, gamepad.A, padKey},
		{gamepad.Release, gamepad.A, padKeyUp},
		{gamepad.Press, gamepad.Down, padKey},
		{gamepad.Repeat, gamepad.Down, padKey},
		{gamepad.Release, gamepad.Down, padNothing},
		{gamepad.Press, gamepad.LB, padKey},
		{gamepad.Press, gamepad.Menu, padMenu},
		{gamepad.Release, gamepad.Menu, padNothing},
		{gamepad.Press, gamepad.View, padNothing},
		{gamepad.Release, gamepad.View, padList},
		{gamepad.Press, gamepad.View, padNothing},
		{gamepad.Press, gamepad.Up, padVolumeUp},
		{gamepad.Repeat, gamepad.Up, padVolumeUp},
		{gamepad.Release, gamepad.Up, padNothing},
		{gamepad.Press, gamepad.Down, padVolumeDown},
		{gamepad.Press, gamepad.Left, padNothing},
		{gamepad.Release, gamepad.View, padNothing},
		{gamepad.Press, gamepad.Menu, padMenu},
		{gamepad.Press, gamepad.View, padBoth},
		{gamepad.Release, gamepad.Menu, padHome},
		{gamepad.Release, gamepad.View, padNothing},
		{gamepad.Press, gamepad.View, padNothing},
		{gamepad.Press, gamepad.Menu, padBoth},
		{gamepad.Release, gamepad.View, padHome},
		{gamepad.Release, gamepad.Menu, padNothing},
		{gamepad.Press, gamepad.Menu, padMenu},
	} {
		if got := p.action(gamepad.Event{Kind: step.kind, Button: step.button}); got != step.want {
			t.Errorf("step %d: %v %v means %d, want %d", i, step.kind, step.button, got, step.want)
		}
	}
}

func TestPadLongPress(t *testing.T) {
	var p pad
	press := func(kind gamepad.Kind, button gamepad.Button, want padAction) {
		t.Helper()
		if got := p.action(gamepad.Event{Kind: kind, Button: button}); got != want {
			t.Fatalf("%v %v means %d, want %d", kind, button, got, want)
		}
	}
	press(gamepad.Press, gamepad.View, padNothing)
	press(gamepad.Press, gamepad.Menu, padBoth)
	first := p.times
	press(gamepad.Release, gamepad.Menu, padHome)
	if p.long(first) {
		t.Error("long after Home")
	}
	press(gamepad.Press, gamepad.Menu, padBoth)
	if p.long(first) {
		t.Error("a late timer took the next press")
	}
	if !p.long(p.times) || p.long(p.times) {
		t.Error("long must be told once")
	}
	press(gamepad.Release, gamepad.View, padNothing)
	press(gamepad.Release, gamepad.Menu, padNothing)
}

func TestPadActsOnce(t *testing.T) {
	for _, test := range []struct {
		front  padFront
		action padAction
		button gamepad.Button
		want   bool
	}{
		{frontHome, padKey, gamepad.A, true},
		{frontHome, padMenu, gamepad.Menu, true},
		// Other applications read the controllers: nothing is done twice.
		{frontOther, padKey, gamepad.Y, false},
		{frontOther, padVolumeUp, gamepad.Up, false},
		{frontOther, padList, gamepad.View, false},
		{frontPlayer, padKey, gamepad.A, false},
		{frontPlayer, padMenu, gamepad.Menu, false},
		{frontPlayer, padKey, gamepad.Y, true},
		{frontPlayer, padVolumeDown, gamepad.Down, true},
		{frontBrowser, padKey, gamepad.Y, false},
		{frontBrowser, padList, gamepad.View, true},
	} {
		if got := test.front.takes(test.action, test.button); got != test.want {
			t.Errorf("in front %d, action %d of %v: %v", test.front, test.action, test.button, got)
		}
	}
}

func TestPadLeads(t *testing.T) {
	for _, test := range []struct {
		pad, input time.Duration
		want       bool
	}{
		{time.Second, time.Minute, true},
		{time.Minute, time.Second, false},
		{200 * time.Millisecond, 0, true}, // a key that the controller made
	} {
		if got := padLeads(test.pad, test.input); got != test.want {
			t.Errorf("a controller %v ago and a key %v ago: %v", test.pad, test.input, got)
		}
	}
}
