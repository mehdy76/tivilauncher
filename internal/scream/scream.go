// Package scream makes Gnarf, a monster of ours, jump at the user with a shriek. The face
// and the voice are computed, and no two are the same.
package scream

import (
	"math/rand/v2"
	"time"
)

// How often it comes.
const (
	Off   = "off"
	Rare  = "rare"
	Often = "often"
)

// waits are the shortest and the longest peace between two screams.
var waits = map[string][2]time.Duration{
	Rare:  {45 * time.Minute, 2 * time.Hour},
	Often: {5 * time.Minute, 20 * time.Minute},
}

// Valid reports whether it is one of the above.
func Valid(often string) bool { return often == Off || waits[often][1] != 0 }

// Wait picks the peace before the next scream. It is zero for Off.
func Wait(often string) time.Duration {
	w := waits[often]
	return w[0] + time.Duration(rand.Float64()*float64(w[1]-w[0])) //nolint:gosec // nothing secret in there
}

const (
	lasts = 1700 * time.Millisecond
	jumps = 220 * time.Millisecond // from far to the whole screen
	fades = 250 * time.Millisecond // at the end
)
