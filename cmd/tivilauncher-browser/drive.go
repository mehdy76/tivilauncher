package main

import (
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"tivilauncher/internal/blocker"
	"tivilauncher/internal/browser"
)

const (
	holdTime    = 500 * time.Millisecond
	openedAfter = 350 * time.Millisecond
	pointerStep = 40 * time.Millisecond
	wheelStep   = 70
	maxDepth    = 8

	usualZoom = 100
	minZoom   = 50
	maxZoom   = 250
	zoomStep  = 10
)

// Names of keys, as a page knows them.
const (
	keyEnter     = "Enter"
	keyEscape    = "Escape"
	keyBackspace = "Backspace"
)

var directions = map[string]string{"ArrowUp": "up", "ArrowDown": "down", "ArrowLeft": "left", "ArrowRight": "right"}

// page is what drives the site. screen does it for real.
type page interface {
	Navigate(address string)
	Reload()
	Back() bool // false when there is nothing to go back to
	Forward()
	SetZoom(percent int)
	Lend()    // the keyboard, to the page, for a moment
	Reclaim() // the keyboard, soon: the page has handled the click
	Scale() float64
	Show(overlay bool) // the window over the page
	Close()
	State() (title, address string, back, forward bool)
}

// driver turns the remote into what happens in the page. Everything in it runs on one
// goroutine, one task after the other, except what tells so.
type driver struct {
	log     *slog.Logger
	request request
	dataDir string
	tools   *devtools
	page    page
	overlay *overlay
	pad     pad
	keys    string // what the keys come from: the remote or a keyboard

	mu    sync.Mutex
	tasks []func()
	wake  chan struct{}

	// path goes from the page to the frame that has the focus.
	path       []*frame
	scene      scene
	fullScreen bool
	pointing   bool
	pointer    map[string]bool // the directions held
	hold       *time.Timer
	held       bool // the press of OK has already done something
	aside      bool // the focus is next to the videos of a feed, where back returns
	told       bool // how the remote goes through a feed
	barTimer   *time.Timer
	failed     string                      // address that does not show, while it is said
	answer     func(ok bool, value string) // to a dialog of the page
	pages      browser.Pages
	kept       browser.Kept
	sites      []string // those of the list shown
	barNumber  int

	// Read by the thread of the window, for each request.
	address  atomic.Value // string
	blocking atomic.Bool
}

func newDriver(r request, dataDir string, log *slog.Logger) *driver {
	d := &driver{log: log, request: r, dataDir: dataDir, wake: make(chan struct{}, 1), pointer: make(map[string]bool), keys: deviceRemote}
	d.address.Store("")
	d.blocking.Store(true)
	return d
}

// post adds a task, from any goroutine.
func (d *driver) post(task func()) {
	d.mu.Lock()
	d.tasks = append(d.tasks, task)
	d.mu.Unlock()
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *driver) after(wait time.Duration, task func()) *time.Timer {
	return time.AfterFunc(wait, func() { d.post(task) })
}

func (d *driver) run() {
	for range d.wake {
		for {
			d.mu.Lock()
			tasks := d.tasks
			d.tasks = nil
			d.mu.Unlock()
			if len(tasks) == 0 {
				break
			}
			for _, task := range tasks {
				task()
			}
		}
	}
}

func (d *driver) warn(what string, err error) {
	if err != nil {
		d.log.Warn("page", "doing", what, "error", err)
	}
}

// modal tells whether the overlay has the remote.
func (d *driver) modal() bool { return d.scene.Show != showNothing }

// key is one of the remote, of a controller or of a keyboard.
func (d *driver) key(name string, repeat, up bool) {
	direction := directions[name]
	if up {
		if direction != "" && d.pointer[direction] {
			delete(d.pointer, direction)
			d.tell("tv.point(" + strconv.Quote(direction) + ", false)")
		}
		if name == keyEnter {
			d.release()
		}
		return
	}
	d.log.Debug("key", "name", name, "repeat", repeat, "show", d.scene.Show)
	if name == keyMenu {
		if d.scene.Show == showMenu {
			d.show(scene{})
		} else {
			d.menu()
		}
		return
	}
	if d.modal() {
		if name != keyEnter || !d.held {
			d.overlay.press(name, repeat)
		}
		return
	}
	switch {
	case direction != "" && d.pointing && !d.fullScreen:
		if !d.pointer[direction] {
			d.pointer[direction] = true
			d.tell("tv.point(" + strconv.Quote(direction) + ", true)")
			if len(d.pointer) == 1 {
				d.follow()
			}
		}
	case direction != "":
		d.move(direction, repeat)
	case name == keyEnter:
		if repeat || d.hold != nil {
			return
		}
		d.held = false
		d.hold = d.after(holdTime, func() {
			if d.hold != nil {
				d.hold, d.held = nil, true
				d.menu()
			}
		})
	case (name == keyEscape || name == keyBackspace) && !repeat:
		d.back()
	}
}

func (d *driver) release() {
	d.held = false
	if d.hold == nil {
		return
	}
	d.hold.Stop()
	d.hold = nil
	d.ok()
}

// char is one written by a real keyboard.
func (d *driver) char(text string) {
	if d.modal() {
		if d.scene.Show == showKeyboard {
			d.overlay.press("+"+text, false)
		}
		return
	}
	var a answer
	if d.leaf() == nil || d.tools.ask(d.leaf(), "tv.field()", &a) != nil {
		return
	}
	switch {
	case a.Did == "type":
		a.Value += text
		d.typeIn(a)
	case text == " ":
		d.ok()
	}
}

// answer is what our script tells: see Answer in frontend/src/browser/page/page.ts.
type answer struct {
	Did      string   `json:"did"`
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	Value    string   `json:"value"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"`
	Submits  bool     `json:"submits"`
	Options  []string `json:"options"`
	Selected int      `json:"selected"`
	Playing  bool     `json:"playing"`
	Time     float64  `json:"time"`
	Length   float64  `json:"length"`
}

func (d *driver) leaf() *frame {
	if len(d.path) == 0 {
		f, err := d.tools.main()
		if err != nil {
			d.warn("find the page", err)
			return nil
		}
		d.path = []*frame{f}
	}
	return d.path[len(d.path)-1]
}

// ask calls our script where the focus is. When a frame has gone, the page around
// answers.
func (d *driver) ask(expression string) (a answer) {
	for range maxDepth {
		f := d.leaf()
		if f == nil {
			return a
		}
		err := d.tools.ask(f, expression, &a)
		if err == nil {
			return a
		}
		d.warn("ask the page", err)
		if len(d.path) == 1 {
			d.path = nil
			return a
		}
		d.path = d.path[:len(d.path)-1]
	}
	return a
}

func (d *driver) tell(expression string) {
	if f := d.leaf(); f != nil {
		d.warn("tell the page", d.tools.ask(f, "void "+expression, nil))
	}
}

func (d *driver) move(direction string, repeat bool) {
	d.do(d.ask("tv.press("+strconv.Quote(direction)+", "+strconv.FormatBool(repeat)+")"), direction)
}

func (d *driver) ok() {
	if d.pointing && !d.fullScreen {
		var at struct{ X, Y float64 }
		if f := d.leaf(); f == nil || d.tools.ask(f, "tv.where()", &at) != nil {
			return
		}
		d.at(at.X, at.Y)
		return
	}
	d.do(d.ask("tv.ok()"), "down")
}

// at clicks where the pointer is, in whatever frame it is.
func (d *driver) at(x, y float64) {
	left, top := x, y
	for range maxDepth {
		a := d.ask("tv.at(" + number(left) + ", " + number(top) + ")")
		if a.Did == "type" || a.Did == "list" {
			d.do(a, "") // the field stays chosen until the overlay has answered
			return
		}
		parent := d.leaf()
		if a.Did != "frame" || parent == nil {
			break
		}
		child, err := d.tools.offered(parent)
		if err != nil {
			break
		}
		cx, cy := d.corner(parent)
		left, top = left-cx, top-cy
		d.path = append(d.path, child)
	}
	d.path = d.path[:min(1, len(d.path))] // the pointer is of the page
	d.click(x, y)
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }

func (d *driver) corner(f *frame) (x, y float64) {
	var c struct{ X, Y float64 }
	d.warn("place a frame", d.tools.ask(f, "tv.corner()", &c))
	return c.X, c.Y
}

func (d *driver) click(x, y float64) {
	d.log.Debug("click", "x", x, "y", y)
	d.page.Lend()
	d.warn("click", d.tools.click(x, y, d.page.Scale(), d.page.Reclaim))
	// A magnifying glass opens a field, which one then wants to fill.
	d.after(openedAfter, func() {
		if d.modal() || d.fullScreen {
			return
		}
		if a := d.ask("tv.opened()"); a.Did == "type" {
			d.typeIn(a)
		}
	})
}

// do carries out what our script answers.
func (d *driver) do(a answer, direction string) {
	for range maxDepth {
		d.log.Debug("answer", "did", a.Did, "depth", len(d.path))
		switch a.Did {
		case "frame":
			a = d.enter(direction)
			continue
		case "none":
			if len(d.path) < 2 {
				return
			}
			// Out of the frame, if there is somewhere to go.
			child := d.path[len(d.path)-1]
			inside := d.path
			d.path = d.path[:len(d.path)-1]
			a = d.ask("tv.press(" + strconv.Quote(direction) + ")")
			if a.Did == "none" && len(d.path) > 1 {
				continue
			}
			if a.Did == "none" || a.Did == "scrolled" {
				d.path = inside
				return
			}
			d.warn("leave a frame", d.tools.ask(child, "tv.leave()", nil))
			continue
		case "click", "wake":
			x, y := a.X, a.Y
			for _, f := range d.path[:max(0, len(d.path)-1)] {
				cx, cy := d.corner(f)
				x, y = x+cx, y+cy
			}
			if a.Did == "wake" {
				d.warn("wake the player", d.tools.mouse("mouseMoved", x, y, d.page.Scale(), nil))
				return
			}
			d.click(x, y)
		case "type":
			d.typeIn(a)
		case "list":
			d.show(scene{Show: showList, Purpose: "select", Label: a.Label, Options: a.Options, Selected: a.Selected})
		case "play":
			d.page.Lend()
			d.tell("tv.watch()")
		case "aside":
			d.aside = true
		case "feed":
			if !d.told {
				d.told = true
				d.note(bar{Note: "feed"})
			}
		case "video":
			d.note(bar{Video: &video{a.Playing, a.Time, a.Length}})
		}
		return
	}
}

// enter goes into the frame that the page offers, or past it.
func (d *driver) enter(direction string) answer {
	parent := d.leaf()
	if parent == nil {
		return answer{}
	}
	child, err := d.tools.offered(parent)
	if err == nil {
		var a answer
		if err = d.tools.ask(child, "tv.enter("+strconv.Quote(direction)+")", &a); err == nil && a.Did != "none" {
			d.tell("tv.entered()")
			d.path = append(d.path, child)
			return a
		}
	}
	d.warn("enter a frame", err)
	d.tell("tv.skip()")
	return d.ask("tv.press(" + strconv.Quote(direction) + ")")
}

// follow moves the mouse with the pointer, and turns its wheel at the edges.
func (d *driver) follow() {
	var at struct {
		X, Y         float64
		Across, Down float64
		Moving       bool
	}
	f := d.leaf()
	if f == nil || d.tools.ask(f, "tv.where()", &at) != nil {
		clear(d.pointer)
		return
	}
	zoom := d.page.Scale()
	if at.Across != 0 || at.Down != 0 {
		d.warn("scroll", d.tools.mouse("mouseWheel", at.X, at.Y, zoom, params{"deltaX": at.Across * wheelStep, "deltaY": at.Down * wheelStep}))
	} else {
		d.warn("move the mouse", d.tools.mouse("mouseMoved", at.X, at.Y, zoom, nil))
	}
	if len(d.pointer) > 0 && !d.modal() {
		d.after(pointerStep, d.follow)
	}
}

func (d *driver) typeIn(a answer) {
	purpose := "field"
	if a.Submits {
		purpose = "search"
	}
	d.show(scene{Show: showKeyboard, Purpose: purpose, Label: a.Label, Value: a.Value, Kind: a.Kind})
}

// back leaves, one after the other, the full screen, what is next to the videos of a feed,
// the page and the program.
func (d *driver) back() {
	if d.fullScreen {
		if f, err := d.tools.main(); err == nil {
			d.warn("leave the full screen", d.tools.ask(f, "tv.leaveFullScreen()", nil))
		}
		return
	}
	if d.aside {
		if d.ask("tv.back()").Did == "moved" {
			d.aside = false
			return
		}
		d.aside = false
	}
	if !d.page.Back() {
		d.page.Close()
	}
}

// show changes what is over the page.
func (d *driver) show(s scene) {
	s.Bar = d.scene.Bar
	d.scene = s
	d.pointerUp()
	d.publish()
}

func (d *driver) pointerUp() {
	if len(d.pointer) == 0 {
		return
	}
	for direction := range d.pointer {
		d.tell("tv.point(" + strconv.Quote(direction) + ", false)")
	}
	clear(d.pointer)
}

func (d *driver) publish() {
	d.overlay.set(d.scene)
	d.page.Show(d.modal() || d.scene.Bar.Number != 0)
}

// givenUp is a page that something else replaced before it showed.
const givenUp = "given-up"

const barTime = 2500 * time.Millisecond

// note shows the bar for a moment, or as long as the page loads.
func (d *driver) note(b bar) {
	_, address, _, _ := d.page.State()
	if b.Host == "" {
		b.Host = browser.Host(address)
	}
	b.Secure = len(address) > 6 && address[:6] == "https:"
	d.barNumber++
	b.Number = d.barNumber
	d.scene.Bar = b
	if d.barTimer != nil {
		d.barTimer.Stop()
	}
	if !b.Loading {
		d.barTimer = d.after(barTime, func() {
			if d.scene.Bar.Number == b.Number {
				d.scene.Bar = bar{}
				d.publish()
			}
		})
	}
	d.publish()
}

func (d *driver) menu() {
	title, address, back, forward := d.page.State()
	d.reload()
	kept, isKept := d.kept.Find(address)
	host := browser.Host(address)
	d.show(scene{Show: showMenu, Page: &pageState{
		Title: browser.Name(title, address), Host: host, Address: address, Back: back, Forward: forward,
		Kept: isKept, Pinned: kept.Pinned, Zoom: d.zoomOf(host), Pointer: d.pointing,
		Blocking: d.blocking.Load(), Blocker: !d.kept.ShowAds,
	}})
}

// chosen carries out an order of the overlay.
func (d *driver) chosen(o order) {
	d.log.Debug("order", "do", o.Do)
	_, address, _, _ := d.page.State()
	host := browser.Host(address)
	was := d.scene
	stays := false
	if o.Do != "zoom" { // the only one that can be done several times
		d.show(scene{})
	} else {
		stays = true
	}
	if d.answer != nil && was.Show == showDialog {
		d.answer(o.Do == "accept", o.Value)
		d.answer = nil
		return
	}
	switch o.Do {
	case "back":
		d.back()
	case "forward":
		d.page.Forward()
	case "reload", "retry":
		d.page.Reload()
	case "address":
		d.show(scene{Show: showKeyboard, Purpose: "address"})
	case "go":
		if to := browser.Address(o.Value, d.request.search); to != "" {
			d.page.Navigate(to)
		}
	case "fill":
		if f := d.leaf(); f != nil {
			value, _ := json.Marshal(o.Value)
			d.tell("tv.fill(" + string(value) + ")")
			if was.Purpose == "search" {
				d.warn("send the field", d.tools.submit(f.session))
			}
		}
		d.leaveField()
	case "choose":
		switch {
		case was.Purpose == "select":
			d.tell("tv.choose(" + strconv.Itoa(o.Index) + ")")
			d.leaveField()
		case o.Index >= 0 && o.Index < len(d.sites):
			d.page.Navigate(d.sites[o.Index])
		}
	case "sites":
		d.listSites()
	case "article":
		d.read()
	case "zoom":
		d.setZoom(host, o.Index)
	case "pointer":
		d.setPointer(host, !d.pointing)
	case browser.Keep, browser.Forget, browser.Pin, browser.Unpin, browser.Allow, browser.Block:
		d.order(o.Do)
	case "leave":
		d.page.Close()
	case "close":
		if was.Show == showError {
			_, address, _, _ := d.page.State()
			if address == d.failed || !d.request.allowed(address, false) { // nothing is behind it
				d.back()
				return
			}
			d.address.Store(address)
			d.setBlocking(browser.Host(address))
			return
		}
		d.leaveField()
	}
	if stays {
		d.menu()
	}
}

// leaveField gives the pointer back to the page once a field of a frame is filled.
func (d *driver) leaveField() {
	if d.pointing && len(d.path) > 1 {
		d.path = d.path[:1]
	}
}

func (d *driver) read() {
	var a *article
	if f, err := d.tools.main(); err == nil {
		d.warn("read the article", d.tools.ask(f, "tv.read()", &a))
	}
	if a == nil {
		d.note(bar{Note: "noArticle"})
		return
	}
	d.show(scene{Show: showArticle, Article: a})
}

func (d *driver) listSites() {
	d.reload()
	d.sites = nil
	var names []string
	for _, s := range append(slices.Clone(d.kept.Sites), d.kept.Shown(d.pages.Recent)...) {
		d.sites = append(d.sites, s.URL)
		names = append(names, s.Name)
	}
	if len(names) == 0 {
		d.show(scene{Show: showKeyboard, Purpose: "address"})
		return
	}
	d.show(scene{Show: showList, Purpose: "sites", Options: names})
}

// What the user keeps.

// reload reads the file of the launcher, which may have changed.
func (d *driver) reload() {
	kept, err := browser.LoadKept(d.dataDir)
	d.warn("read the favourites", err)
	if err == nil {
		d.kept = kept
	}
	_, address, _, _ := d.page.State()
	d.setBlocking(browser.Host(address))
}

// hidesCookies tells whether to start the extension. The choice holds until the browser
// closes.
func (d *driver) hidesCookies() bool {
	if d.request.extension == "" {
		return false
	}
	kept, err := browser.LoadKept(d.dataDir)
	d.warn("read the settings", err)
	return !kept.ShowCookies
}

func (d *driver) setBlocking(host string) {
	blocking := !d.kept.ShowAds && !slices.Contains(d.kept.Allowed, host)
	// The orders that the launcher has not carried out yet.
	for _, o := range d.pages.Orders {
		if o.Number > d.kept.Handled && browser.Host(o.URL) == host {
			switch o.Do {
			case browser.Allow:
				blocking = false
			case browser.Block:
				blocking = !d.kept.ShowAds
			}
		}
	}
	d.blocking.Store(blocking)
}

// blocks runs on the thread of the window.
func (d *driver) blocks(address string) bool {
	if d.request.private(address) {
		return true
	}
	page, _ := d.address.Load().(string)
	return d.blocking.Load() && address != page && blocker.Default().Blocks(address, page)
}

func (d *driver) save() { d.warn("save the pages", d.pages.Save(d.dataDir)) }

// order asks the launcher for something about this site.
func (d *driver) order(do string) {
	title, address, _, _ := d.page.State()
	if !browser.ValidSite(address) {
		return
	}
	o := browser.Order{Do: do, URL: address, Name: browser.Name(title, address)}
	for _, p := range d.pages.Recent {
		if browser.Host(p.URL) == browser.Host(address) && p.Image != "" {
			o.Image = p.Image
			break
		}
	}
	d.pages.Ask(o, d.kept.Handled)
	d.save()
	if err := browser.TellChanged(); err != nil {
		d.log.Info("the launcher will know later", "error", err)
	}
	if do == browser.Allow || do == browser.Block {
		d.setBlocking(browser.Host(address))
		d.page.Reload()
		return
	}
	d.note(bar{Note: do})
}

func (d *driver) zoomOf(host string) int {
	if zoom := d.pages.Zoom[host]; zoom >= minZoom && zoom <= maxZoom {
		return zoom
	}
	return usualZoom
}

func (d *driver) setZoom(host string, by int) {
	zoom := min(maxZoom, max(minZoom, d.zoomOf(host)+by*zoomStep))
	if d.pages.Zoom == nil {
		d.pages.Zoom = make(map[string]int)
	}
	if zoom == usualZoom {
		delete(d.pages.Zoom, host)
	} else {
		d.pages.Zoom[host] = zoom
	}
	d.page.SetZoom(zoom)
	d.save()
}

func (d *driver) setPointer(host string, on bool) {
	d.pages.Pointer = slices.DeleteFunc(d.pages.Pointer, func(h string) bool { return h == host })
	if on {
		d.pages.Pointer = append(d.pages.Pointer, host)
	}
	d.save()
	d.point(on)
	if on {
		d.note(bar{Note: "pointer"})
	}
}

func (d *driver) point(on bool) {
	if len(d.path) > 1 {
		d.warn("leave a frame", d.tools.ask(d.leaf(), "tv.leave()", nil))
		d.path = d.path[:1]
	}
	d.pointing = on
	d.tell("tv.pointer(" + strconv.FormatBool(on) + ")")
}

// rest pauses what plays in the page and its frames, or lets it go on.
func (d *driver) rest(yes bool) {
	frames, err := d.tools.all()
	d.warn("find the frames", err)
	for _, f := range frames {
		d.warn("rest", d.tools.ask(f, "tv.rest("+strconv.FormatBool(yes)+")", nil))
	}
}

// What happens in the page.

func (d *driver) starting(address string) {
	host := browser.Host(address)
	d.path = nil
	d.aside = false
	clear(d.pointer)
	d.pointing = slices.Contains(d.pages.Pointer, host)
	d.setBlocking(host)
	d.page.SetZoom(d.zoomOf(host))
	// The browser tries by itself what failed, and gives up at once.
	if d.scene.Show == showError && address != d.failed || d.scene.Show == showArticle {
		d.scene = scene{Bar: d.scene.Bar}
	}
	d.note(bar{Host: host, Loading: true})
}

// completed gets what kept the page from showing, "" when it shows, or givenUp.
func (d *driver) completed(failure string) {
	d.note(bar{})
	if failure == givenUp {
		return
	}
	if failure != "" {
		d.failed, _ = d.address.Load().(string)
		d.show(scene{Show: showError, Kind: failure, Label: browser.Host(d.failed)})
		return
	}
	d.failed = ""
	if d.scene.Show == showError {
		d.show(scene{})
	}
	if d.pointing {
		d.tell("tv.pointer(true)")
	}
}

// seen remembers a page once it has its name and its icon.
func (d *driver) seen(image string) {
	title, address, _, _ := d.page.State()
	if !browser.ValidSite(address) {
		return
	}
	d.pages.See(browser.Page{URL: address, Name: title, Image: image, At: time.Now()})
	d.save()
	_ = browser.TellChanged() // it reads the file anyway when it starts
}

func (d *driver) question(kind, message, value string, reply func(ok bool, value string)) {
	_, address, _, _ := d.page.State()
	d.show(scene{Show: showDialog, Kind: kind, Label: message, Value: value, Page: &pageState{Host: browser.Host(address)}})
	d.answer = reply
}

// start reads what is kept, before the first page.
func (d *driver) start() {
	pages, err := browser.LoadPages(d.dataDir)
	d.warn("read the pages", err)
	d.pages = pages
	d.reload()
}

func (d *driver) setFullScreen(on bool) {
	d.fullScreen = on
	d.path = nil // the script of each frame knows which one fills the screen
	d.pointerUp()
	if !on && d.pointing {
		d.tell("tv.pointer(true)")
	}
}
