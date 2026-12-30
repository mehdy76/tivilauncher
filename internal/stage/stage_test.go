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
		if o.Plays != (o.Mode != Paused) || o.Mode == Behind && !o.Heard {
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
	keep := func(s *Stage) { s.Keep() }
	alone := func(s *Stage) { s.Alone() }
	away := func(id string) func(*Stage) { return func(s *Stage) { s.PutAway(id) } }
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
		"put away": {
			{full("a"), "app: a main heard"},
			{full("b"), "app: b main heard, a paused"},
			{away("b"), "page: b paused, a paused"},
			{back, "page: b paused, a paused"},
			{full("a"), "app: a main heard, b paused"},
			{closed("a"), "page: b paused"}, // it does not come back by itself
			{full("b"), "app: b main heard"},
			{full("c"), "app: c main heard, b paused"},
			{closed("c"), "app: b main heard"}, // chosen since
			{full("c"), "app: c main heard, b paused"},
			{corner("b"), "app: c main heard, b corner"},
			{over(Switcher), "switcher: c main heard, b corner"},
			{away("b"), "switcher: c main heard, b paused"},
			{corner("b"), "switcher: c main heard, b corner"},
			{away("c"), "page: b corner heard, c paused"},
			{away("b"), "page: c paused, b paused"},
			{away("none"), "page: c paused, b paused"},
		},
		"put away while heard behind": {
			{full("a"), "app: a main heard"},
			{keep, "page: a behind heard"},
			{away("a"), "page: a paused"},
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
		"the sound goes on behind a page": {
			{full("a"), "app: a main heard"},
			{over(Home), "home: a main heard"},
			{keep, "page: a behind heard"},
			{keep, "page: a behind heard"},
			{full("a"), "app: a main heard"},
			{keep, "page: a behind heard"},
			{full("b"), "app: b main heard, a paused"},
			{keep, "page: b behind heard, a paused"},
			{leave, "page: b paused, a paused"},
			{keep, "page: b paused, a paused"},
			{full("b"), "app: b main heard, a paused"},
			{keep, "page: b behind heard, a paused"},
			{back, "app: b main heard, a paused"},
			{keep, "page: b behind heard, a paused"},
			{closed("b"), "page: a paused"},
		},
		"the sound goes on behind a page, not that of the corner": {
			{full("a"), "app: a main heard"},
			{full("b"), "app: b main heard, a paused"},
			{corner("a"), "app: b main heard, a corner"},
			{keep, "page: b behind heard, a corner"},
			{alone, "page: b paused, a corner heard"},
			{full("web"), "app: web main heard, a corner heard, b paused"},
			{keep, "page: web paused, a corner heard, b paused"},
			{full("web"), "app: web main heard, a corner heard, b paused"},
			{corner("b"), "app: web main heard, b corner, a paused"},
		},
		"the sound goes on behind the browser": {
			{full("a"), "app: a main heard"},
			{full("web"), "app: web main heard, a behind heard"},
			{full("web"), "app: web main heard, a behind heard"},
			{over(Home), "home: web main heard, a behind heard"},
			{keep, "page: web paused, a behind heard"},
			{full("web"), "app: web main heard, a behind heard"},
			{closed("web"), "app: a main heard"},
			{full("web"), "app: web main heard, a behind heard"},
			{corner("web"), "app: a main heard, web corner"},
			{full("web"), "app: web main heard, a corner heard"},
			{alone, "app: web main heard, a corner"},
			{keep, "page: web behind heard, a corner"},
			{full("b"), "app: b main heard, a corner, web paused"},
			{full("web"), "app: web main heard, a corner, b behind heard"},
			{leave, "page: web paused, a corner heard, b paused"},
		},
		"closing behind the page": {
			{full("a"), "app: a main heard"},
			{full("b"), "app: b main heard, a paused"},
			{leave, "page: b paused, a paused"},
			{closed("b"), "page: a paused"},
			{closed("b"), "page: a paused"},
			{back, "page: a paused"},
		},
		"the list over the page, with nothing open": {
			{over(Switcher), "switcher: "},
			{over(Switcher), "switcher: "},
			{back, "page: "},
			{over(Menu), "page: "},
			{over(Card), "page: "},
		},
		"the list over the page changes nothing that is heard": {
			{full("a"), "app: a main heard"},
			{corner("a"), "page: a corner heard"},
			{over(Switcher), "switcher: a corner heard"},
			{back, "page: a corner heard"},
			{over(Switcher), "switcher: a corner heard"},
			{full("a"), "app: a main heard"},
		},
		"the list over the page, with what is heard behind": {
			{full("a"), "app: a main heard"},
			{full("web"), "app: web main heard, a behind heard"},
			{keep, "page: web paused, a behind heard"},
			{closed("web"), "page: a behind heard"},
			{over(Switcher), "switcher: a behind heard"},
			{back, "page: a behind heard"},
		},
		"the last one closed from the list": {
			{full("a"), "app: a main heard"},
			{corner("a"), "page: a corner heard"},
			{func(s *Stage) { s.Add("b") }, "page: a corner heard, b paused"},
			{over(Switcher), "switcher: a corner heard, b paused"},
			{corner("b"), "switcher: b corner heard, a paused"},
			{closed("a"), "switcher: b corner heard"},
			{closed("b"), "page: "},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := Stage{Quiet: "web"}
			for i, step := range steps {
				step.do(&s)
				if got := say(&s); got != step.want {
					t.Fatalf("step %d: %q, want %q", i, got, step.want)
				}
			}
		})
	}
}
