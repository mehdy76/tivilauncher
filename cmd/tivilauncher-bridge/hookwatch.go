package main

import "time"

// hookGrace is added to the ghost timeout before declaring the hook lost.
const hookGrace = 200 * time.Millisecond

// hookWatch detects that Windows silently removed the keyboard hook, which it
// does to hooks that once answered too slowly, for instance around sleep. Some
// buttons always cause a ghost key: intercepting none means the hook is gone.
type hookWatch struct {
	armed      bool
	due        time.Duration
	suppressed int // ghosts suppressed before the press
}

// expect arms the watch. A check already pending keeps its earlier deadline.
func (w *hookWatch) expect(due time.Duration, suppressed int) {
	if !w.armed {
		*w = hookWatch{armed: true, due: due, suppressed: suppressed}
	}
}

func (w *hookWatch) deadline() (time.Duration, bool) { return w.due, w.armed }

// lost reports, once per check, whether the expected ghost never came.
func (w *hookWatch) lost(now time.Duration, suppressed int) bool {
	if !w.armed || now < w.due {
		return false
	}
	w.armed = false
	return suppressed == w.suppressed
}
