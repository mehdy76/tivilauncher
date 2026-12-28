// Package x11 talks to the X server and to the window manager. The other packages must
// not open a connection by themselves: xgb keeps what it knows of the extensions in maps
// that all its connections share without a lock, so they are filled only once, here.
package x11

import (
	"errors"
	"fmt"
	"io"
	"log"
	"sync"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/composite"
	"github.com/jezek/xgb/damage"
	"github.com/jezek/xgb/dpms"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/render"
	"github.com/jezek/xgb/res"
	"github.com/jezek/xgb/screensaver"
	"github.com/jezek/xgb/shape"
	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// Names of the extensions, for Has.
const (
	Composite   = "Composite"
	Damage      = "DAMAGE"
	DPMS        = "DPMS"
	RandR       = "RANDR"
	Render      = "RENDER"
	Resource    = "X-Resource"
	ScreenSaver = "MIT-SCREEN-SAVER"
	Shape       = "SHAPE"
	XFixes      = "XFIXES"
	XTest       = "XTEST"
)

// Conn is a connection to the X server. Its methods are safe for concurrent use.
type Conn struct {
	*xgb.Conn
	Root xproto.Window

	mu    sync.Mutex
	atoms map[string]xproto.Atom
}

var known struct {
	sync.Mutex
	opcodes map[string]byte // of the extensions, nil until the first connection
}

// Dial opens a connection of its own, for what waits for events. The caller must read
// them, or nothing else is received, and close it.
func Dial() (*Conn, error) {
	known.Lock()
	defer known.Unlock()
	if known.opcodes == nil {
		xgb.Logger = log.New(io.Discard, "", 0) // it would tell the end of the session
		c, err := xgb.NewConn()
		if err != nil {
			return nil, unavailable(err)
		}
		known.opcodes = extensions(c)
		c.Close()
	}
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, unavailable(err)
	}
	conn.ExtLock.Lock()
	for name, opcode := range known.opcodes {
		conn.Extensions[name] = opcode
	}
	conn.ExtLock.Unlock()
	c := &Conn{Conn: conn, Root: xproto.Setup(conn).DefaultScreen(conn).Root, atoms: make(map[string]xproto.Atom)}
	c.announce()
	return c, nil
}

func unavailable(err error) error { return fmt.Errorf("no X server: %w", err) }

// extensions returns those of the server.
func extensions(c *xgb.Conn) map[string]byte {
	for _, prepare := range []func(*xgb.Conn) error{
		composite.Init, damage.Init, dpms.Init, randr.Init, render.Init, res.Init,
		screensaver.Init, shape.Init, xfixes.Init, xtest.Init,
	} {
		_ = prepare(c) // missing: Has tells it
	}
	opcodes := make(map[string]byte)
	c.ExtLock.RLock()
	defer c.ExtLock.RUnlock()
	for name, opcode := range c.Extensions {
		opcodes[name] = opcode
	}
	return opcodes
}

// announce tells the server the versions spoken, without which it refuses the rest.
func (c *Conn) announce() {
	if c.Has(XFixes) {
		_, _ = xfixes.QueryVersion(c.Conn, 5, 0).Reply()
	}
	if c.Has(Composite) {
		_, _ = composite.QueryVersion(c.Conn, 0, 4).Reply()
	}
	if c.Has(Damage) {
		_, _ = damage.QueryVersion(c.Conn, 1, 1).Reply()
	}
	if c.Has(Render) {
		_, _ = render.QueryVersion(c.Conn, 0, 11).Reply()
	}
	if c.Has(RandR) {
		_, _ = randr.QueryVersion(c.Conn, 1, 5).Reply()
	}
	if c.Has(Resource) {
		_, _ = res.QueryVersion(c.Conn, 1, 2).Reply()
	}
}

// Has reports whether the server has an extension. A request of a missing one panics.
func (c *Conn) Has(extension string) bool {
	c.ExtLock.RLock()
	defer c.ExtLock.RUnlock()
	_, found := c.Extensions[extension]
	return found
}

// Need returns an error when the server lacks one of the extensions.
func (c *Conn) Need(extensions ...string) error {
	for _, name := range extensions {
		if !c.Has(name) {
			return errors.New("the X server has no " + name + " extension")
		}
	}
	return nil
}

var shared struct {
	sync.Mutex
	conn *Conn
}

// Shared returns the connection of the program, opened when it is first needed, and
// again if it was lost. Nobody may close it, or ask it for events.
func Shared() (*Conn, error) {
	shared.Lock()
	defer shared.Unlock()
	if shared.conn != nil {
		return shared.conn, nil
	}
	c, err := Dial()
	if err != nil {
		return nil, err
	}
	shared.conn = c
	go func() {
		// Errors of the requests that nobody checks: most are about windows just closed.
		for {
			if event, err := c.WaitForEvent(); event == nil && err == nil {
				break
			}
		}
		shared.Lock()
		if shared.conn == c {
			shared.conn = nil
		}
		shared.Unlock()
	}()
	return c, nil
}
