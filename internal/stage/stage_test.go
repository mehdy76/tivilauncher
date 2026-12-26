package stage

import (
	"strings"
	"testing"
)

// say describes a stage: "app: youtube main heard, twitch corner".
func say(s *Stage) string {
	var parts []string
	for _, o := range s.List() {
		part := o.ID + " " + string(o.Mode)
		if o.Heard {
			part += " heard"
		}
		if o.Plays != (o.Mode != Paused) {
			part += " WRONG"
		}
		parts = append(parts, part)
	}
	layer := string(s.Layer())
	if layer == "" {
		layer = "page"
	}
	return layer + ": " + strings.Join(parts, ", ")
}

func TestStage(t *testing.T) {
	type step struct {
		do   func(*Stage)
		want string
	}
	full := func(id string) func(*Stage) { return func(s *Stage) { s.Full(id) } }
	corner := func(id string) func(*Stage) { return func(s *Stage) { s.ToCorner(id) } }
	closed := func(id string) func(*Stage) { return func(s *Stage) { s.Closed(id) } }
	over := func(l Layer) func(*Stage) { return func(s *Stage) { s.Over(l) } }
	leave := func(s *Stage) { s.Leave() }
	back := func(s *Stage) { s.Return() }
	for name, steps := range map[string][]step{
		"a second application pauses the first": {
			{full("a"), "app: a main heard"},
			{full("b"), "app: b main heard, a paused"},
			{over(Switcher), "switcher: b main heard, a paused"},
			{full("a"), "app: a main heard, b paused"},
		},
		"corner": {
			{full("a"), "app: a main heard"},
			{full("b"), "app: b main heard, a paused"},
			{corner("b"), "app: a main heard, b corner"},
			{full("b"), "app: b main heard, a corner"},
			{full("c"), "app: c main heard, a corner, b paused"},
			{func(s *Stage) {
				c := s.Clone()
				s.Fill("a")
				s.Fill("a")
				got := say(s)
				*s = c
				if got != "app: a main heard, c paused, b paused" {
					t.Error(got)
				}
			}, "app: c main heard, a corner, b paused"},
			{corner("c"), "app: a main heard, c corner, b paused"},
			{corner("b"), "app: a main heard, b corner, c paused"},
			{closed("a"), "app: b main heard, c paused"},
			{closed("b"), "app: c main heard"},
			{closed("c"), "page: "},
		},
		"a corner alone is heard over the page": {
			{full("a"), "app: a main heard"},
			{corner("a"), "page: a corner heard"},
			{full("b"), "app: b main heard, a corner"},
			{closed("a"), "app: b main heard"},
		},
		"home": {
			{full("a"), "app: a main heard"},
			{over(Home), "home: a main heard"},
			{back, "app: a main heard"},
			{over(Home), "home: a main heard"},
			{leave, "page: a paused"},
			{over(Home), "page: a paused"},
			{corner("a"), "page: a corner heard"},
			{full("a"), "app: a main heard"},
		},
		"home does not bring another application back": {
			{full("a"), "app: a main heard"},
			{full("b"), "app: b main heard, a paused"},
			{over(Home), "home: b main heard, a paused"},
			{closed("b"), "page: a paused"},
		},
		"home keeps the corner": {
			{full("a"), "app: a main heard"},
			{full("b"), "app: b main heard, a paused"},
			{corner("a"), "app: b main heard, a corner"},
			{leave, "page: b paused, a corner heard"},
			{full("a"), "app: a main heard, b paused"},
		},
		"closing behind the page": {
			{full("a"), "app: a main heard"},
			{full("b"), "app: b main heard, a paused"},
			{leave, "page: b paused, a paused"},
			{closed("b"), "page: a paused"},
			{closed("b"), "page: a paused"},
			{back, "page: a paused"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var s Stage
			for i, step := range steps {
				step.do(&s)
				if got := say(&s); got != step.want {
					t.Fatalf("step %d: %q, want %q", i, got, step.want)
				}
			}
		})
	}
}
