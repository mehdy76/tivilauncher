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
		{gamepad.Press, gamepad.Menu, padHome},
		{gamepad.Release, gamepad.View, padNothing},
		{gamepad.Release, gamepad.Menu, padNothing},
		{gamepad.Press, gamepad.Menu, padMenu},
	} {
		if got := p.action(gamepad.Event{Kind: step.kind, Button: step.button}); got != step.want {
			t.Errorf("step %d: %v %v means %d, want %d", i, step.kind, step.button, got, step.want)
		}
	}
}
