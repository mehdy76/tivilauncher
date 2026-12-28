// Package hotkey receives global hotkeys, whichever window has the focus.
package hotkey

import (
	"errors"
	"fmt"
	"sync"

	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/remote"
	"tivilauncher/internal/x11"
)

// Mode tells what holding a key does.
type Mode uint32

const (
	Repeat Mode = 0
	Once   Mode = 1
)

// Listen calls handler with the virtual-key code of each hotkey pressed, one at a time.
// It fails if another program, or another call, owns one of the keys.
func Listen(keys []uint32, mode Mode, handler func(key uint32)) (stop func(), err error) {
	// The server frees the keys of a connection that closes, and refuses the same key to
	// another connection only.
	c, err := x11.Dial()
	if err != nil {
		return nil, err
	}
	byCode, err := grab(c, keys)
	if err != nil {
		c.Close()
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		released := make(map[xproto.Keycode]xproto.Timestamp)
		for {
			event, failure := c.WaitForEvent()
			switch e := event.(type) {
			case nil:
				if failure == nil {
					return // closed
				}
			case xproto.KeyReleaseEvent:
				released[e.Detail] = e.Time
			case xproto.KeyPressEvent:
				key, ours := byCode[e.Detail]
				at, before := released[e.Detail]
				// X repeats a key as a release and a press at the very same time.
				if ours && (mode == Repeat || !before || at != e.Time) {
					handler(key)
				}
			}
		}
	}()
	return sync.OnceFunc(func() {
		c.Close()
		<-done
	}), nil
}

// grab takes the keys, with no modifier held, by the code they have.
func grab(c *x11.Conn, keys []uint32) (map[xproto.Keycode]uint32, error) {
	// A key with CapsLock or NumLock lit is another one for X.
	locks := []uint16{0, xproto.ModMaskLock}
	if numLock := c.NumLock(); numLock != 0 {
		locks = append(locks, numLock, numLock|xproto.ModMaskLock)
	}
	byCode := make(map[xproto.Keycode]uint32)
	for _, key := range keys {
		code, known := x11.KeyCode(remote.Key(key))
		if !known {
			return nil, fmt.Errorf("no key code for key 0x%02X", key)
		}
		byCode[code] = key
		for _, lock := range locks {
			err := xproto.GrabKeyChecked(c.Conn, false, c.Root, lock, code, xproto.GrabModeAsync, xproto.GrabModeAsync).Check()
			var taken xproto.AccessError
			if errors.As(err, &taken) {
				return nil, fmt.Errorf("another program owns key 0x%02X: %w", key, err)
			}
			if err != nil {
				return nil, fmt.Errorf("XGrabKey 0x%02X: %w", key, err)
			}
		}
	}
	return byCode, nil
}
