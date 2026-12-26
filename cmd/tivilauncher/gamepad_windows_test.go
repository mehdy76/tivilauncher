package main

import (
	"testing"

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
		{gamepad.Press, gamepad.LB, padNothing},
		{gamepad.Press, gamepad.Menu, padMenu},
		{gamepad.Release, gamepad.Menu, padNothing},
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
