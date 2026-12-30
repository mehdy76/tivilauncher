// Package stage decides which applications show, where, and which one is heard. It
// knows nothing of Windows.
package stage

import "slices"

// Layer is what receives the remote.
type Layer string

const (
	Page     Layer = ""         // the page of the launcher, opaque
	App      Layer = "app"      // an application
	Home     Layer = "home"     // the home screen, transparent, over an application
	Switcher Layer = "switcher" // the list of the open applications, over anything
	Card     Layer = "card"     // the microphone and the assistant, over one
	Menu     Layer = "menu"     // the Power menu, over one
)

// Mode is where an open application is.
type Mode string

const (
	Main   Mode = "main" // fills the screen
	Corner Mode = "corner"
	Paused Mode = "paused" // behind, and silent
	Behind Mode = "behind" // the same, but still heard
)

// Open is an application that runs.
type Open struct {
	ID    string
	Mode  Mode
	Heard bool // at most one is, besides Quiet
	Plays bool // else it has to be paused
}

// Stage holds the open applications. The zero value has none. At most two of them
// show, and the page fills the screen when there is no main one.
type Stage struct {
	// Quiet is an application that may have nothing to say: what was heard goes on
	// behind it, until Alone.
	Quiet string

	layer  Layer
	main   string
	corner string
	// kept is heard although something else fills the screen: the page, or Quiet.
	kept   string
	recent []string // every open one, the last used first
	away   []string // those that were put away: none comes back by itself
}

// Layer returns what receives the remote.
func (s *Stage) Layer() Layer { return s.layer }

// Main returns the application that fills the screen, maybe under the page, or "".
func (s *Stage) Main() string { return s.main }

// Corner returns the application in the corner, or "".
func (s *Stage) Corner() string { return s.corner }

// Kept returns what is heard although something else fills the screen, or "".
func (s *Stage) Kept() string { return s.kept }

// Shows reports whether an application fills the screen, maybe under a layer.
func (s *Stage) Shows(id string) bool { return id != "" && s.main == id && s.layer != Page }

// Has reports whether an application is open.
func (s *Stage) Has(id string) bool { return slices.Contains(s.recent, id) }

// Next returns the application to go to once the one that shows closes, or "".
func (s *Stage) Next() string {
	for _, id := range s.recent {
		if id != s.main && id != s.corner && !slices.Contains(s.away, id) {
			return id
		}
	}
	return ""
}

// List returns the open applications: the main one, the one in the corner, then the
// last used first.
func (s *Stage) List() []Open {
	list := make([]Open, 0, len(s.recent))
	add := func(id string, mode Mode) {
		o := Open{ID: id, Mode: mode}
		switch mode {
		case Main:
			o.Plays = s.layer != Page
			o.Heard = o.Plays
			if !o.Plays {
				o.Mode = Paused
			}
		case Corner:
			o.Plays = true
			o.Heard = s.heard() == id
		}
		if id == s.kept && o.Mode == Paused {
			o.Mode, o.Plays, o.Heard = Behind, true, true
		}
		list = append(list, o)
	}
	if s.main != "" {
		add(s.main, Main)
	}
	if s.corner != "" {
		add(s.corner, Corner)
	}
	for _, id := range s.recent {
		if id != s.main && id != s.corner {
			add(id, Paused)
		}
	}
	return list
}

// heard is the application that is listened to, or "".
func (s *Stage) heard() string {
	switch {
	case s.kept != "":
		return s.kept
	case s.main != "" && s.layer != Page:
		return s.main
	}
	return s.corner
}

// Full makes an application the main one, opening it if needed. The one in the corner
// changes places with it.
func (s *Stage) Full(id string) {
	s.kept = s.heard()
	if id != s.Quiet || id == s.kept {
		s.kept = ""
	}
	if id == s.corner {
		s.corner = ""
		if s.main != "" && s.layer != Page {
			s.corner = s.main
		}
	}
	s.main, s.layer = id, App
	s.use(id)
}

// Fill does the same without a change of places: the corner ends up empty.
func (s *Stage) Fill(id string) {
	if id == s.corner {
		s.corner = ""
	}
	s.Full(id)
}

// ToCorner puts an application in the corner. When it was the main one, the one in
// the corner takes its place, or else the last one used, or else the page.
func (s *Stage) ToCorner(id string) {
	if id == s.corner {
		return
	}
	s.away = slices.DeleteFunc(s.away, func(other string) bool { return other == id })
	if !s.Has(id) {
		s.recent = append(s.recent, id)
	}
	if s.corner != "" && s.corner == s.kept {
		s.kept = "" // it loses its place
	}
	if id == s.main {
		next := s.corner
		if next == "" && s.layer != Page && s.layer != Home && s.layer != Menu {
			next = s.Next()
		}
		if s.layer == Page {
			next = ""
		}
		s.corner, s.main = id, ""
		s.settle(next)
		return
	}
	s.corner = id
}

// PutAway leaves an application open behind, silent, until it is chosen again. The page
// takes the place of the main one.
func (s *Stage) PutAway(id string) {
	if !s.Has(id) {
		return
	}
	if id == s.kept {
		s.kept = ""
	}
	switch id {
	case s.corner:
		s.corner = ""
	case s.main:
		s.main, s.layer = "", Page
	}
	if !slices.Contains(s.away, id) {
		s.away = append(s.away, id)
	}
}

// Closed forgets an application. What shows then follows the same rules.
func (s *Stage) Closed(id string) {
	if !s.Has(id) {
		return
	}
	is := func(other string) bool { return other == id }
	s.recent, s.away = slices.DeleteFunc(s.recent, is), slices.DeleteFunc(s.away, is)
	if id == s.kept {
		s.kept = ""
	}
	if s.layer == Switcher && len(s.recent) == 0 {
		s.layer = Page // nothing is left to list
	}
	switch id {
	case s.corner:
		s.corner = ""
	case s.main:
		s.main = ""
		if s.layer == Page {
			return
		}
		next := s.corner
		if s.layer == Home || s.layer == Menu {
			// The user is choosing something: nothing takes the screen over.
			next = ""
		} else if next == "" {
			next = s.Next()
		}
		if next == s.corner {
			s.corner = ""
		}
		s.settle(next)
	}
}

// settle gives the screen to next, or to the page.
func (s *Stage) settle(next string) {
	if next == "" {
		s.layer = Page
		return
	}
	s.main, s.kept = next, ""
	s.use(next)
}

func (s *Stage) use(id string) {
	is := func(other string) bool { return other == id }
	s.recent, s.away = slices.DeleteFunc(s.recent, is), slices.DeleteFunc(s.away, is)
	s.recent = slices.Insert(s.recent, 0, id)
}

// Over shows a layer over the main application. Without one that shows, nothing
// changes, but for the list of the applications: it also goes over the page, when
// there is no main one.
func (s *Stage) Over(layer Layer) bool {
	if layer == Switcher && s.main == "" {
		s.layer = layer
		return true
	}
	if s.main == "" || s.layer == Page || layer == Page {
		return false
	}
	s.layer = layer
	return true
}

// Leave gives the whole screen to the page. The main application stays where it is,
// paused, for Return.
func (s *Stage) Leave() { s.layer, s.kept = Page, "" }

// Keep does the same, but what was heard goes on behind the page.
func (s *Stage) Keep() {
	if s.layer != Page && s.kept == "" {
		s.kept = s.main
	}
	s.layer = Page
}

// Alone pauses what goes on behind: something else is heard now.
func (s *Stage) Alone() { s.kept = "" }

// Return goes back to the main application, and reports whether there is one.
func (s *Stage) Return() bool {
	if s.main == "" {
		s.layer = Page
		return false
	}
	if s.kept == s.main {
		s.kept = ""
	}
	s.layer = App
	return true
}

// Add tells of an application that opened behind the others.
func (s *Stage) Add(id string) {
	if !s.Has(id) {
		s.recent = append(s.recent, id)
	}
}

// Clone returns a copy, to come back to it.
func (s *Stage) Clone() Stage {
	c := *s
	c.recent, c.away = slices.Clone(s.recent), slices.Clone(s.away)
	return c
}
