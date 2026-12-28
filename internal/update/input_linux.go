package update

import (
	"sync"
	"time"

	"github.com/jezek/xgb/screensaver"
	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/x11"
)

// noDisplay is how long ago the last press was when nothing can tell.
const noDisplay = 24 * time.Hour

// resetMargin is how much later than KeepAwake the server may count its own start over.
const resetMargin = 50 * time.Millisecond

// lastAwake is what KeepAwake hides from the server, for which it is a press like any other.
var lastAwake struct {
	sync.Mutex
	at    time.Time // the last call
	press time.Time // the last real press before it
}

// SinceInput returns how long ago a key was pressed, on the remote included.
func SinceInput() time.Duration {
	lastAwake.Lock()
	defer lastAwake.Unlock()
	return sinceInput()
}

func sinceInput() time.Duration {
	c, err := x11.Shared()
	if err != nil || c.Need(x11.ScreenSaver) != nil {
		return noDisplay
	}
	info, err := screensaver.QueryInfo(c.Conn, xproto.Drawable(c.Root)).Reply()
	if err != nil || info == nil {
		return noDisplay
	}
	return realInput(time.Duration(info.MsSinceUserInput)*time.Millisecond, time.Now(), lastAwake.at, lastAwake.press)
}

// realInput tells a press from a call of KeepAwake: idle is what the server counts.
func realInput(idle time.Duration, now, awakeAt, press time.Time) time.Duration {
	if !awakeAt.IsZero() && idle+resetMargin >= now.Sub(awakeAt) {
		return max(idle, now.Sub(press))
	}
	return idle
}

// KeepAwake starts the delay before the screen turns black over, once. It is also the one
// before sleep: in the session of the TV no program watches for idleness, and logind does
// nothing by itself (IdleAction=ignore, unless someone changed it), so the PC only sleeps
// when the launcher asks. What would come to watch, as xautolock, looks at the same clock.
func KeepAwake() {
	lastAwake.Lock()
	defer lastAwake.Unlock()
	c, err := x11.Shared()
	if err != nil {
		return
	}
	press := time.Now().Add(-sinceInput())
	if xproto.ForceScreenSaverChecked(c.Conn, xproto.ScreenSaverReset).Check() == nil {
		lastAwake.at, lastAwake.press = time.Now(), press
	}
}
