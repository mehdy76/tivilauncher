package main

import "time"

// A page can hang or go blank while its program looks fine, and nobody can
// close it without a keyboard. It answers "alive" when asked: silence means
// trouble, but only in front, since Windows may suspend hidden pages.
const (
	watchdogInterval = 5 * time.Second
	reloadAfter      = 6  // missed signs of life in a row
	giveUpAfter      = 12 // the supervisor then starts the launcher again
)

type rescue int

const (
	rescueNone rescue = iota
	rescueReload
	rescueRestart
)

// watchdog counts ticks rather than time, which jumps when the PC wakes up.
type watchdog struct{ missed int }

func (w *watchdog) tick(inFront, alive bool) rescue {
	if alive || !inFront {
		w.missed = 0
		return rescueNone
	}
	w.missed++
	switch {
	case w.missed == reloadAfter:
		return rescueReload
	case w.missed >= giveUpAfter:
		return rescueRestart
	}
	return rescueNone
}
