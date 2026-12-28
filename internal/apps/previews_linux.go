package apps

import (
	"sync"
	"time"

	"github.com/jezek/xgb/composite"
	"github.com/jezek/xgb/damage"
	"github.com/jezek/xgb/render"
	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"

	"tivilauncher/internal/x11"
)

const (
	// frameTime is the least between two drawings of the pictures: 30 a second.
	frameTime = 33 * time.Millisecond
	// restShare bounds what they cost: they rest this many times as long as they took.
	restShare = 3
	// resizePoll is how often to look at the sizes of the windows.
	resizePoll = 500 * time.Millisecond
)

// Previews are live pictures drawn over a window of this program: windows inside it, in
// which the server scales what the others show, as soon as it changes. Its methods are
// safe for concurrent use.
type Previews struct {
	host func() uintptr

	mu      sync.Mutex
	conn    *x11.Conn // of its own, for the events, nil until the first picture
	formats map[xproto.Visualid]render.Pictformat
	drawn   uintptr            // the window that thumbs are in
	thumbs  map[uintptr]*thumb // by source
	wake    chan struct{}
}

type thumb struct {
	source, top, child xproto.Window // top is the source, or its frame
	from, to           render.Picture
	damage             damage.Damage
	area               Preview
	at                 rectangle // in the host
	width, height      int32     // of the source
	dirty              bool
}

// NewPreviews draws in the window that host returns, 0 while there is none.
func NewPreviews(host func() uintptr) *Previews {
	return &Previews{host: host, thumbs: make(map[uintptr]*thumb), wake: make(chan struct{}, 1)}
}

// Show replaces the pictures shown. A window that has gone is left out.
func (p *Previews) Show(list []Preview) {
	host := p.host()
	p.mu.Lock()
	defer p.mu.Unlock()
	if host != p.drawn {
		p.keep(nil)
		p.drawn = host
	}
	shown := make(map[uintptr]bool)
	if host != 0 && p.connect() {
		for _, preview := range list {
			shown[preview.Source] = p.show(preview)
		}
	}
	p.keep(shown)
}

// Clear removes all the pictures.
func (p *Previews) Clear() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.keep(nil)
}

// connect needs p.mu, like all below.
func (p *Previews) connect() bool {
	if p.conn != nil {
		return true
	}
	c, err := x11.Dial()
	if err != nil {
		return false
	}
	if c.Need(x11.Composite, x11.Damage, x11.Render, x11.Shape) != nil {
		c.Close()
		return false
	}
	reply, err := render.QueryPictFormats(c.Conn).Reply()
	if err != nil {
		c.Close()
		return false
	}
	p.conn, p.formats = c, make(map[xproto.Visualid]render.Pictformat)
	for _, screen := range reply.Screens {
		for _, depth := range screen.Depths {
			for _, visual := range depth.Visuals {
				p.formats[visual.Visual] = visual.Format
			}
		}
	}
	gone := make(chan struct{})
	go p.listen(c, gone)
	go p.paint(c, gone)
	return true
}

// listen notes what changed.
func (p *Previews) listen(c *x11.Conn, gone chan<- struct{}) {
	defer close(gone)
	for {
		event, failure := c.WaitForEvent()
		if event == nil && failure == nil {
			break
		}
		if e, ok := event.(damage.NotifyEvent); ok {
			p.mu.Lock()
			for _, t := range p.thumbs {
				if t.damage == e.Damage {
					t.dirty = true
				}
			}
			p.mu.Unlock()
			select {
			case p.wake <- struct{}{}:
			default:
			}
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn == c {
		p.conn = nil
		clear(p.thumbs) // gone with the connection
	}
}

// paint draws what changed, at a pace that the PC can follow. Without any picture it
// only waits.
func (p *Previews) paint(c *x11.Conn, gone <-chan struct{}) {
	ticker := time.NewTicker(resizePoll)
	defer ticker.Stop()
	for {
		resized := false
		select {
		case <-gone:
			return
		case <-p.wake:
		case <-ticker.C:
			resized = true
		}
		start := time.Now()
		p.mu.Lock()
		drawn := p.conn == c && p.drawDirty(resized)
		p.mu.Unlock()
		if drawn {
			c.Sync() // the server has drawn it
			time.Sleep(max(frameTime-time.Since(start), restShare*time.Since(start)))
		}
	}
}

func (p *Previews) drawDirty(resized bool) (drawn bool) {
	for source, t := range p.thumbs {
		if resized && !p.fit(t) {
			p.drop(source)
			continue
		}
		if t.dirty {
			p.draw(t)
			drawn = true
		}
	}
	return drawn
}

func (p *Previews) keep(shown map[uintptr]bool) {
	for source := range p.thumbs {
		if !shown[source] {
			p.drop(source)
		}
	}
	if p.conn != nil {
		p.conn.Sync()
	}
}

func (p *Previews) drop(source uintptr) {
	t := p.thumbs[source]
	delete(p.thumbs, source)
	c := p.conn.Conn
	damage.Destroy(c, t.damage)
	render.FreePicture(c, t.from)
	render.FreePicture(c, t.to)
	xproto.DestroyWindow(c, t.child)
	composite.UnredirectWindow(c, t.top, composite.RedirectAutomatic)
}

func (p *Previews) show(preview Preview) bool {
	t := p.thumbs[preview.Source]
	if t == nil {
		if t = p.open(xproto.Window(preview.Source)); t == nil {
			return false
		}
		p.thumbs[preview.Source] = t
	}
	t.area = preview
	if !p.fit(t) {
		return false // keep drops it
	}
	if t.dirty {
		p.draw(t)
	}
	return true
}

// open makes the picture of a window, nil when it has none.
func (p *Previews) open(source xproto.Window) *thumb {
	c, host := p.conn.Conn, xproto.Window(p.drawn)
	from, err := xproto.GetWindowAttributes(c, source).Reply()
	if err != nil || from.MapState != xproto.MapStateViewable {
		return nil
	}
	to, err := xproto.GetWindowAttributes(c, host).Reply()
	if err != nil {
		return nil
	}
	t := &thumb{source: source, top: p.top(source)}
	// The ids only fail when the connection is lost: so do the requests then.
	t.child, _ = xproto.NewWindowId(c)
	t.from, _ = render.NewPictureId(c)
	t.to, _ = render.NewPictureId(c)
	t.damage, _ = damage.NewDamageId(c)
	// Its own picture, whole even when it is covered. The compositor already asks for it,
	// unless it draws a game directly.
	composite.RedirectWindow(c, t.top, composite.RedirectAutomatic)
	if err := xproto.CreateWindowChecked(c, 0, t.child, host, 0, 0, 1, 1, 0,
		xproto.WindowClassInputOutput, 0, 0, nil).Check(); err != nil {
		return nil
	}
	letThrough(p.conn, t.child)
	create := func(id render.Picture, w xproto.Window, visual xproto.Visualid) error {
		return render.CreatePictureChecked(c, id, xproto.Drawable(w), p.formats[visual],
			render.CpSubwindowMode, []uint32{xproto.SubwindowModeIncludeInferiors}).Check()
	}
	if create(t.from, source, from.Visual) != nil || create(t.to, t.child, to.Visual) != nil ||
		damage.CreateChecked(c, t.damage, xproto.Drawable(source), damage.ReportLevelNonEmpty).Check() != nil {
		p.thumbs[uintptr(source)] = t
		p.drop(uintptr(source))
		return nil
	}
	const bilinear = "bilinear"
	render.SetPictureFilter(c, t.from, uint16(len(bilinear)), bilinear, nil)
	return t
}

// top returns the window right below the root that holds another one.
func (p *Previews) top(w xproto.Window) xproto.Window {
	for {
		tree, err := xproto.QueryTree(p.conn.Conn, w).Reply()
		if err != nil || tree.Parent == tree.Root || tree.Parent == 0 {
			return w
		}
		w = tree.Parent
	}
}

// fit puts a picture where it must be for the sizes that the windows have now, and
// reports whether both still show.
func (p *Previews) fit(t *thumb) bool {
	c := p.conn.Conn
	host, err := xproto.GetGeometry(c, xproto.Drawable(p.drawn)).Reply()
	if err != nil {
		return false
	}
	state, err := xproto.GetWindowAttributes(c, t.source).Reply()
	if err != nil || state.MapState != xproto.MapStateViewable {
		return false
	}
	source, err := xproto.GetGeometry(c, xproto.Drawable(t.source)).Reply()
	if err != nil {
		return false
	}
	width, height := int32(source.Width), int32(source.Height)
	at := fit(t.area, int32(host.Width), int32(host.Height), width, height)
	at.Right, at.Bottom = max(at.Right, at.Left+1), max(at.Bottom, at.Top+1)
	if at == t.at && width == t.width && height == t.height {
		return true
	}
	t.at, t.width, t.height, t.dirty = at, width, height, true
	w, h := at.Right-at.Left, at.Bottom-at.Top
	// From a point of the small picture to one of the large one, in 1/65536.
	render.SetPictureTransform(c, t.from, render.Transform{
		Matrix11: render.Fixed(int64(width) << 16 / int64(w)),
		Matrix22: render.Fixed(int64(height) << 16 / int64(h)),
		Matrix33: 1 << 16,
	})
	xproto.ConfigureWindow(c, t.child,
		xproto.ConfigWindowX|xproto.ConfigWindowY|xproto.ConfigWindowWidth|xproto.ConfigWindowHeight|xproto.ConfigWindowStackMode,
		[]uint32{uint32(at.Left), uint32(at.Top), uint32(w), uint32(h), xproto.StackModeAbove})
	return true
}

func (p *Previews) draw(t *thumb) {
	c := p.conn.Conn
	t.dirty = false
	// First, so that what changes meanwhile is told again.
	damage.Subtract(c, t.damage, xfixes.RegionNone, xfixes.RegionNone)
	xproto.MapWindow(c, t.child)
	width, height := uint16(t.at.Right-t.at.Left), uint16(t.at.Bottom-t.at.Top)
	render.Composite(c, render.PictOpSrc, t.from, render.PictureNone, t.to, 0, 0, 0, 0, 0, 0, width, height)
	// A transparent window is on black, as on its own.
	render.FillRectangles(c, render.PictOpOverReverse, t.to, render.Color{Alpha: 0xFFFF},
		[]xproto.Rectangle{{Width: width, Height: height}})
}
