// Package keyboard injects keystrokes. On Linux nothing intercepts any: the bridge reads
// the devices of the remote itself, and keeps them from the X server.
package keyboard

import (
	"fmt"
	"time"

	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"

	"tivilauncher/internal/remote"
	"tivilauncher/internal/x11"
)

// Send injects one key transition into the foreground window.
func Send(key remote.Key, down bool) error {
	code, known := x11.KeyCode(key)
	if !known {
		return fmt.Errorf("no key code for key %v", key)
	}
	c, err := open()
	if err != nil {
		return err
	}
	return press(c, code, down)
}

// Replay does the same for a key of a real keyboard. X11 has nothing to mark it with.
func Replay(key remote.Key, down bool) error { return Send(key, down) }

func open() (*x11.Conn, error) {
	c, err := x11.Shared()
	if err != nil {
		return nil, err
	}
	return c, c.Need(x11.XTest)
}

func press(c *x11.Conn, code xproto.Keycode, down bool) error {
	kind := byte(xproto.KeyRelease)
	if down {
		kind = xproto.KeyPress
	}
	if err := xtest.FakeInputChecked(c.Conn, kind, byte(code), 0, c.Root, 0, 0, 0).Check(); err != nil {
		return fmt.Errorf("XTestFakeKeyEvent %d: %w", code, err)
	}
	return nil
}

const (
	releasePoll = 10 * time.Millisecond
	// releaseMargin lets the window in front receive the release.
	releaseMargin = 30 * time.Millisecond
)

// WaitReleased waits until the keys that a remote sends to a window are up: a window
// that gets the focus meanwhile would receive their release.
func WaitReleased(limit time.Duration) {
	c, err := x11.Shared()
	if err != nil {
		return
	}
	waited := false
	for deadline := time.Now().Add(limit); held(c) && time.Now().Before(deadline); {
		waited = true
		time.Sleep(releasePoll)
	}
	if waited {
		time.Sleep(releaseMargin)
	}
}

func held(c *x11.Conn) bool {
	reply, err := xproto.QueryKeymap(c.Conn).Reply()
	if err != nil || reply == nil {
		return false
	}
	for _, key := range []remote.Key{remote.KeyEnter, remote.KeyEscape, remote.KeyBackspace, remote.KeyUp, remote.KeyDown, remote.KeyLeft, remote.KeyRight} {
		if code, _ := x11.KeyCode(key); reply.Keys[code/8]&(1<<(code%8)) != 0 {
			return true
		}
	}
	return false
}
