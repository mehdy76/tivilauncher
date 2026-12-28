package webview

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// firstPage is what the browser opens before it is told where to go. For any address that
	// is not of the web, "about:blank" included, Chrome would open its own page instead.
	firstPage = "data:text/html,<body%20bgcolor=black>"
	// statusFailed is a server that does not answer as it should.
	statusFailed Status = 12
	// closeTime is how long the browser has to end by itself.
	closeTime = 5 * time.Second

	// guardWorld is where the script below runs, out of reach of pages, and guardBinding
	// how it speaks.
	guardWorld   = "tivilauncher-guard"
	guardBinding = "tivilauncherTell"
)

// guardScript tells what the DevTools protocol does not. Links to other programs do
// nothing: Chrome would ask in a window of its own.
const guardScript = `{
const tell = (what) => { try { globalThis.` + guardBinding + `(what); } catch {} };
document.addEventListener("fullscreenchange", () => tell(document.fullscreenElement ? "full" : "whole"), true);
window.addEventListener("contextmenu", (event) => { event.preventDefault(); tell("menu"); }, true);
const elsewhere = (name) => {
  if (!name || /^_(self|top|parent)$/i.test(name)) return false;
  const frame = 'iframe[name="' + CSS.escape(name) + '"], frame[name="' + CSS.escape(name) + '"]';
  for (let from = window; ; from = from.parent) {
    try { if (from.document.querySelector(frame)) return false; } catch {}
    if (from === from.parent) return true;
  }
};
// inPlace opens in this window, for this time, what asks for another one.
const inPlace = (node) => {
  if (!elsewhere(node.getAttribute("target") ?? document.querySelector("base[target]")?.target)) return;
  const before = node.getAttribute("target");
  node.setAttribute("target", "_top");
  setTimeout(() => before === null ? node.removeAttribute("target") : node.setAttribute("target", before));
};
document.addEventListener("submit", (event) => { if (event.target instanceof HTMLFormElement) inPlace(event.target); }, true);
const known = new Set(["http:", "https:", "javascript:", "blob:", "data:", "about:"]);
window.addEventListener("click", (event) => {
  for (const node of event.composedPath()) {
    if (node instanceof HTMLAnchorElement || node instanceof HTMLAreaElement) {
      if (node.hasAttribute("href") && !known.has(node.protocol)) { event.preventDefault(); event.stopImmediatePropagation(); }
      else if (node.hasAttribute("href")) inPlace(node);
      return;
    }
  }
}, true);
}`

// openScript runs in the pages, for "open" there to give no window and use this one: Chrome
// has no option for that. Without a click, nothing opens.
const openScript = `window.open = new Proxy(window.open, { apply(open, on, [address, name, ...more]) {
  name = name === undefined ? "_blank" : String(name);
  let known = /^_(self|top|parent)$/i.test(name);
  if (!known && !name.startsWith("_")) try { known = Boolean(window.frames[name]?.window); } catch { known = true; }
  if (known) return Reflect.apply(open, on, [address, name, ...more]);
  if (address && navigator.userActivation.isActive) Reflect.apply(open, on, [address, "_top"]);
  return null;
} });`

// refusals are the permissions that the settings of the profile already refuse, as the
// DevTools protocol names them. Some browsers do not know them all.
var refusals = []string{
	"geolocation", "notifications", "camera", "microphone", "midi", "clipboard-read", "background-sync", "background-fetch",
	"idle-detection", "window-management", "local-fonts", "payment-handler", "nfc", "accelerometer", "gyroscope", "magnetometer",
	"ambient-light-sensor", "display-capture", "captured-surface-control", "local-network-access", "keyboard-lock", "pointer-lock",
	"persistent-storage", "storage-access", "top-level-storage-access",
}

// View is a page in a window.
type View struct {
	peer   *peer
	chrome *chrome // nil in the tests
	guest  *guest  // the same
	events Events
	script string

	// Two sessions of the same page: one for what this package looks after, and one for
	// Call and On, for neither to change the settings of the other.
	guard, page string
	target      string // the page itself
	density     float64

	mu        sync.Mutex
	closing   bool
	listeners map[string][]func(session, params string)
	history   history
	reading   bool // the history is asked for
	again     bool // and changed since
	area      Rect
	zoom      float64

	// For the goroutine of the events only.
	frame    string // of the page itself
	told     string // the navigation that Starting has seen
	loading  bool   // and that Completed has not
	status   Status
	guarding map[string]bool // the sessions of the frames
	strays   map[string]bool // the pages that opened beside this one
}

type history struct {
	Index   int     `json:"currentIndex"`
	Entries []entry `json:"entries"`
}

type entry struct {
	ID    int    `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

func (h history) at(i int) entry {
	if i < 0 || i >= len(h.Entries) {
		return entry{}
	}
	return h.Entries[i]
}

// isFirst knows the page that the browser opened with. No site can open one like it.
func isFirst(address string) bool {
	return strings.HasPrefix(address, "data:") || address == "about:blank"
}

// before returns the page before. The one that the browser opened with is none.
func (h history) before() (entry, bool) {
	if h.Index < 1 || h.Index == 1 && isFirst(h.at(0).URL) {
		return entry{}, false
	}
	return h.at(h.Index - 1), true
}

func (h history) after() (entry, bool) { return h.at(h.Index + 1), h.Index+1 < len(h.Entries) }

// Open prepares a page in a window, and gives it once the browser has started.
func Open(o Options, ready func(*View, error)) error {
	c, err := start(o)
	if err != nil {
		return err
	}
	v := &View{chrome: c, closing: true} // until it is given
	guest, err := newGuest(o.Window, c.cmd.Process.Pid, c.class, func() {
		v.peer.work.add(func() { tell(v.events.Focused) })
	}, &mouse{send: v.point})
	if err != nil {
		_, _ = c.in.Close(), c.out.Close()
		return err
	}
	v.guest = guest
	v.join(c.in, c.out, o)
	go guest.watch()
	go func() {
		err := v.prepare()
		if err == nil {
			err = guest.adopt(v.peer.done)
		}
		if err == nil {
			err = v.peer.call(v.guard, "Page.bringToFront", params{}, nil)
		}
		if err == nil {
			v.mu.Lock()
			select {
			case <-v.peer.done:
				err = errGone
			default:
				v.closing = false
			}
			v.mu.Unlock()
		}
		if err != nil {
			v.Close()
			ready(nil, errors.Join(errors.New("the browser does not start"), err))
			return
		}
		ready(v, nil)
	}()
	return nil
}

// point does in the page what the mouse does above it, in pixels.
func (v *View) point(asked params, done func()) {
	x, y := asked["x"].(int16), asked["y"].(int16)
	asked["x"], asked["y"] = float64(x)/v.density, float64(y)/v.density
	v.peer.send(v.page, "Input.dispatchMouseEvent", asked, func(json.RawMessage, error) { done() })
}

func tell(f func()) {
	if f != nil {
		f()
	}
}

// join starts to listen to the browser.
func (v *View) join(in io.Reader, out io.WriteCloser, o Options) {
	v.events, v.script, v.density = o.Events, o.Script, density(split(o.Arguments))
	v.listeners, v.guarding = make(map[string][]func(string, string)), make(map[string]bool)
	v.strays = make(map[string]bool)
	v.zoom = 1
	if v.density == 0 {
		v.density = 1
	}
	started := make(chan struct{})
	v.peer = newPeer(in, out, func(m message) {
		<-started
		v.happened(m)
	}, v.ended)
	close(started)
}

// ended is the end of the browser, wanted or not.
func (v *View) ended() {
	if v.guest != nil {
		v.guest.close()
	}
	v.mu.Lock()
	closing := v.closing
	v.closing = true
	v.mu.Unlock()
	if !closing && v.events.Crashed != nil {
		v.events.Crashed(true)
	}
}

type target struct {
	ID   string `json:"targetId"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

// prepare finds the page and looks after it before anything shows there.
func (v *View) prepare() error {
	p := v.peer
	if err := p.call("", "Browser.getVersion", params{}, nil); err != nil {
		return err
	}
	if err := p.call("", "Browser.setDownloadBehavior", params{"behavior": "deny", "eventsEnabled": true}, nil); err != nil {
		return err
	}
	for _, name := range refusals {
		p.send("", "Browser.setPermission", params{"permission": params{"name": name}, "setting": "denied"}, nil)
	}
	var page target
	for deadline := time.Now().Add(windowTime); page.ID == ""; {
		var got struct {
			Targets []target `json:"targetInfos"`
		}
		if err := p.call("", "Target.getTargets", params{}, &got); err != nil {
			return err
		}
		for _, t := range got.Targets {
			if t.Type == "page" {
				page = t
				break
			}
		}
		if page.ID == "" {
			if time.Now().After(deadline) {
				return errors.New("the browser has no page")
			}
			time.Sleep(windowPoll)
		}
	}
	v.target = page.ID // before setDiscoverTargets, which tells of the others
	for _, session := range []*string{&v.guard, &v.page} {
		var got struct {
			Session string `json:"sessionId"`
		}
		if err := p.call("", "Target.attachToTarget", params{"targetId": page.ID, "flatten": true}, &got); err != nil {
			return err
		}
		*session = got.Session
	}
	var tree struct {
		Tree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := p.call(v.guard, "Page.getFrameTree", params{}, &tree); err != nil {
		return err
	}
	known := make(chan struct{})
	p.work.add(func() {
		v.frame = tree.Tree.Frame.ID
		close(known)
	})
	select {
	case <-known:
	case <-p.done:
		return errGone
	}
	// Nothing opens before all of it is done: what a page could reach depends on it.
	// For the whole browser: a worker that starts again would ask for something before its
	// own could do it. Passwords that a server asks for show a window: refused as well.
	if err := p.call("", "Fetch.enable", params{"patterns": []params{{"urlPattern": "*"}}, "handleAuthRequests": true}, nil); err != nil {
		return err
	}
	for _, step := range v.protections() {
		if err := p.call(v.guard, step.method, step.params, nil); err != nil && !step.optional {
			return err
		}
	}
	if err := p.call(v.guard, "Network.enable", params{"maxTotalBufferSize": 1, "maxResourceBufferSize": 1}, nil); err != nil {
		return err
	}
	// Pages opened beside this one, and the workers that outlive a page.
	if err := p.call("", "Target.setDiscoverTargets", params{"discover": true}, nil); err != nil {
		return err
	}
	if err := p.call("", "Target.setAutoAttach", params{
		"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true,
		"filter": []params{{"type": "service_worker"}, {"type": "shared_worker"}},
	}, nil); err != nil {
		return err
	}
	return nil
}

type step struct {
	method   string
	params   params
	optional bool
}

// protections are what the page and each frame of another process get.
func (v *View) protections() []step {
	steps := []step{
		{method: "Page.enable"},
		{method: "Runtime.enable"}, // or the binding is in no page that opens later
		{method: "Runtime.addBinding", params: params{"name": guardBinding, "executionContextName": guardWorld}},
		{method: "Page.addScriptToEvaluateOnNewDocument", params: params{"source": guardScript, "worldName": guardWorld, "runImmediately": true}},
		{method: "Page.addScriptToEvaluateOnNewDocument", params: params{"source": openScript, "runImmediately": true}},
	}
	if v.script != "" {
		steps = append(steps, step{method: "Page.addScriptToEvaluateOnNewDocument", params: params{"source": v.script, "runImmediately": true}})
	}
	return append(steps, step{method: "Target.setAutoAttach", params: params{
		"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true,
		"filter": []params{{"type": "iframe"}, {"type": "worker"}},
	}}, step{method: "Inspector.enable", optional: true},
		// Keys to sign in with, of which there are none then: Chrome would ask for them in a
		// window that the remote cannot close.
		step{method: "WebAuthn.enable", params: params{"enableUI": false}, optional: true})
}

// happened gets the events of the browser, one after the other.
func (v *View) happened(m message) {
	read := func(out any) bool { return json.Unmarshal(m.Params, out) == nil }
	if m.Method == "Target.attachedToTarget" {
		var e struct {
			Session string `json:"sessionId"`
			Target  target `json:"targetInfo"`
		}
		if read(&e) && (m.Session == "" || m.Session == v.guard || v.guarding[m.Session]) {
			v.attached(e.Session, e.Target)
			return
		}
	}
	if m.Session != "" && m.Session != v.guard && !v.guarding[m.Session] {
		v.pass(m)
		return
	}
	switch m.Method {
	case "Fetch.requestPaused":
		v.request(m)
	case "Fetch.authRequired":
		var e struct {
			ID string `json:"requestId"`
		}
		if read(&e) {
			v.peer.send(m.Session, "Fetch.continueWithAuth", params{"requestId": e.ID, "authChallengeResponse": params{"response": "CancelAuth"}}, nil)
		}
	case "Network.loadingFailed":
		var e struct {
			ID    string `json:"requestId"`
			Error string `json:"errorText"`
		}
		if read(&e) && m.Session == v.guard && e.ID == v.told {
			v.status = statusOf(e.Error)
		}
	case "Page.frameNavigated":
		v.navigated(m)
	case "Page.navigatedWithinDocument", "Page.frameStoppedLoading":
		var e struct {
			Frame string `json:"frameId"`
		}
		if !read(&e) || e.Frame != v.frame {
			return
		}
		v.readHistory()
		if m.Method == "Page.frameStoppedLoading" {
			v.completed()
		}
	case "Page.windowOpen":
		var e struct {
			URL string `json:"url"`
		}
		if read(&e) && v.events.NewWindow != nil {
			v.events.NewWindow(e.URL)
		}
	case "Page.javascriptDialogOpening":
		v.dialog(m)
	case "Runtime.bindingCalled":
		var e struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		if !read(&e) || e.Name != guardBinding {
			return
		}
		switch {
		case e.Payload == "menu":
			tell(v.events.Menu)
		case m.Session == v.guard && v.events.FullScreen != nil: // it knows of its frames
			v.events.FullScreen(e.Payload == "full")
		}
	case "Browser.downloadWillBegin":
		tell(v.events.Download)
	case "Inspector.targetCrashed":
		if m.Session == v.guard && v.events.Crashed != nil {
			v.loading = false
			v.events.Crashed(false)
		}
	case "Target.targetCreated":
		// One that opened all the same.
		var e struct {
			Target target `json:"targetInfo"`
		}
		if read(&e) && e.Target.Type == "page" && e.Target.ID != v.target {
			v.strays[e.Target.ID] = true
			v.peer.send("", "Target.closeTarget", params{"targetId": e.Target.ID}, nil)
		}
	case "Target.targetDestroyed":
		var e struct {
			ID string `json:"targetId"`
		}
		if read(&e) && v.strays[e.ID] { // Chrome hides the page behind a window that it opens
			delete(v.strays, e.ID)
			v.peer.send(v.guard, "Page.bringToFront", params{}, nil)
		}
	case "Target.targetInfoChanged":
		var e struct {
			Target target `json:"targetInfo"`
		}
		if read(&e) && e.Target.Type == "page" { // its title
			v.readHistory()
		}
	case "Target.detachedFromTarget":
		var e struct {
			Session string `json:"sessionId"`
		}
		if read(&e) {
			delete(v.guarding, e.Session)
		}
	}
}

// pass gives an event to those who asked for it with On.
func (v *View) pass(m message) {
	v.mu.Lock()
	listeners := v.listeners[m.Method]
	v.mu.Unlock()
	session := m.Session
	if session == v.page {
		session = ""
	}
	for _, listener := range listeners {
		listener(session, string(m.Params))
	}
}

// attached looks after a frame of another process, or a worker, then lets it start.
func (v *View) attached(session string, t target) {
	if t.Type == "page" {
		return // one of our two sessions, that prepare looks after
	}
	if t.Type == "iframe" {
		v.guarding[session] = true
		for _, step := range v.protections() {
			v.peer.send(session, step.method, step.params, nil)
		}
	}
	v.peer.send(session, "Runtime.runIfWaitingForDebugger", params{}, nil)
}

// request lets a request go, or not. Each one waits for the answer.
func (v *View) request(m message) {
	var e struct {
		ID      string `json:"requestId"`
		Request struct {
			URL string `json:"url"`
		} `json:"request"`
		Frame   string `json:"frameId"`
		Type    string `json:"resourceType"`
		Network string `json:"networkId"`
	}
	if json.Unmarshal(m.Params, &e) != nil {
		return
	}
	refuse := func(reason string) {
		v.peer.send(m.Session, "Fetch.failRequest", params{"requestId": e.ID, "errorReason": reason}, nil)
	}
	if e.Type == "Document" {
		inner := e.Frame != v.frame
		if !v.starting(e.Request.URL, inner, e.Network) {
			refuse("Aborted")
			return
		}
	}
	if v.events.Request != nil && v.events.Request(e.Request.URL) {
		refuse("BlockedByClient")
		return
	}
	v.peer.send(m.Session, "Fetch.continueRequest", params{"requestId": e.ID}, nil)
}

func (v *View) starting(address string, inner bool, navigation string) bool {
	if v.events.Starting != nil && !v.events.Starting(address, inner) {
		return false
	}
	if !inner {
		v.told, v.loading, v.status = navigation, true, StatusOK
	}
	return true
}

// navigated is a page that replaces another. Those kept by the browser, or given by a
// worker of the site, come without a request.
func (v *View) navigated(m message) {
	var e struct {
		Frame struct {
			ID, ParentID, URL, LoaderID, UnreachableURL string
		} `json:"frame"`
		Type string `json:"type"`
	}
	if json.Unmarshal(m.Params, &e) != nil || m.Session != v.guard || e.Frame.ParentID != "" {
		return
	}
	v.frame = e.Frame.ID // it may change with the site
	v.readHistory()
	if e.Frame.UnreachableURL != "" || isFirst(e.Frame.URL) {
		return
	}
	if e.Frame.LoaderID != v.told && !v.starting(e.Frame.URL, false, e.Frame.LoaderID) {
		v.peer.send(v.guard, "Page.stopLoading", params{}, nil)
		v.peer.send(v.guard, "Page.navigate", params{"url": firstPage}, nil)
		return
	}
	if e.Type == "BackForwardCacheRestore" { // whole already
		v.completed()
	}
}

func (v *View) completed() {
	if !v.loading {
		return
	}
	v.loading = false
	if v.events.Completed != nil {
		v.events.Completed(v.status)
	}
}

// statusOf reads why Chromium did not get a page.
func statusOf(text string) Status {
	switch text = strings.TrimPrefix(text, "net::"); {
	case strings.HasPrefix(text, "ERR_CERT_"):
		return StatusCertFirst
	case text == "ERR_ABORTED", strings.HasPrefix(text, "ERR_BLOCKED_BY_"):
		return StatusCanceled
	case text == "ERR_INTERNET_DISCONNECTED", text == "ERR_NETWORK_CHANGED":
		return StatusOffline
	case text == "ERR_NAME_NOT_RESOLVED", text == "ERR_NAME_RESOLUTION_FAILED":
		return StatusNotFound
	case text == "ERR_TIMED_OUT", text == "ERR_CONNECTION_TIMED_OUT":
		return StatusTimeout
	}
	return statusFailed
}

// dialog lets the page wait without stopping the rest.
func (v *View) dialog(m message) {
	var e struct {
		Message string `json:"message"`
		Kind    string `json:"type"`
		Value   string `json:"defaultPrompt"`
	}
	if json.Unmarshal(m.Params, &e) != nil {
		return
	}
	var once sync.Once
	answer := func(ok bool, value string) {
		once.Do(func() {
			v.peer.send(m.Session, "Page.handleJavaScriptDialog", params{"accept": ok, "promptText": value}, nil)
		})
	}
	kind, known := map[string]DialogKind{"alert": DialogAlert, "confirm": DialogConfirm, "prompt": DialogPrompt}[e.Kind]
	switch {
	case e.Kind == "beforeunload":
		answer(true, "")
	case !known || v.events.Dialog == nil:
		answer(false, "")
	default:
		v.events.Dialog(kind, e.Message, e.Value, answer)
	}
}

// readHistory asks where the page is, once at a time, and tells when it has changed.
func (v *View) readHistory() {
	v.mu.Lock()
	busy := v.reading
	v.reading, v.again = true, busy
	v.mu.Unlock()
	if busy {
		return
	}
	v.peer.send(v.guard, "Page.getNavigationHistory", params{}, func(result json.RawMessage, err error) {
		var h history
		if err == nil {
			err = json.Unmarshal(result, &h)
		}
		v.mu.Lock()
		again := v.again
		v.reading, v.again = false, false
		before := v.history
		if err == nil {
			v.history = h
		}
		v.mu.Unlock()
		if again && err == nil {
			v.readHistory()
		}
		if err == nil && (before.at(before.Index) != h.at(h.Index) || before.Index != h.Index || len(before.Entries) != len(h.Entries)) {
			v.peer.work.add(func() { tell(v.events.Changed) })
		}
	})
}

func (v *View) now() history {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.history
}

// Close ends the page and its browser, without waiting.
func (v *View) Close() {
	v.mu.Lock()
	v.closing = true
	v.mu.Unlock()
	v.peer.send("", "Browser.close", params{}, nil)
	if v.chrome == nil {
		return
	}
	time.AfterFunc(closeTime, func() {
		select {
		case <-v.peer.done:
		default:
			_ = v.chrome.cmd.Process.Kill()
			_ = v.chrome.in.Close()
		}
	})
}

// Navigate goes to an address.
func (v *View) Navigate(address string) error {
	if _, err := url.Parse(address); err != nil {
		return err
	}
	select {
	case <-v.peer.done:
		return errGone
	default:
	}
	v.peer.send(v.guard, "Page.navigate", params{"url": address}, nil)
	return nil
}

func (v *View) Reload() { v.peer.send(v.guard, "Page.reload", params{}, nil) }
func (v *View) Stop()   { v.peer.send(v.guard, "Page.stopLoading", params{}, nil) }

func (v *View) Back() {
	if to, ok := v.now().before(); ok {
		v.goTo(to)
	}
}

func (v *View) Forward() {
	if to, ok := v.now().after(); ok {
		v.goTo(to)
	}
}

func (v *View) goTo(to entry) {
	v.peer.send(v.guard, "Page.navigateToHistoryEntry", params{"entryId": to.ID}, nil)
}

func (v *View) CanBack() bool {
	_, ok := v.now().before()
	return ok
}

func (v *View) CanForward() bool {
	_, ok := v.now().after()
	return ok
}

func (v *View) Address() string { h := v.now(); return h.at(h.Index).URL }
func (v *View) Title() string   { h := v.now(); return h.at(h.Index).Title }

// Lay puts the page in a part of its window, in pixels. zoom is 1 for 100 %.
func (v *View) Lay(area Rect, zoom float64) error {
	v.mu.Lock()
	same := v.area == area && v.zoom == zoom
	v.area, v.zoom = area, zoom
	v.mu.Unlock()
	if same {
		return nil
	}
	if v.guest != nil {
		if err := v.guest.lay(area); err != nil {
			return err
		}
	}
	const whole = 0.005 // of 100 %
	if math.Abs(zoom-1) < whole {
		v.peer.send(v.guard, "Emulation.clearDeviceMetricsOverride", params{}, nil)
		return nil
	}
	// Chrome has no way to zoom a page to any percentage from here. It is told that the
	// page is another size, then draws it at that of the window.
	size := func(pixels int32) int { return max(1, int(math.Round(float64(pixels)/v.density/zoom))) }
	v.peer.send(v.guard, "Emulation.setDeviceMetricsOverride", params{
		"width": size(area.Right - area.Left), "height": size(area.Bottom - area.Top), "scale": zoom,
		"deviceScaleFactor": 0, "mobile": false, "dontSetVisibleSize": true,
	}, nil)
	return nil
}

// Moved has nothing to do: the page is a part of the window.
func (v *View) Moved() {}

// Focus has nothing to do either: a page always thinks that it has the keyboard once
// Emulation.setFocusEmulationEnabled said so, and a click is enough to fill the screen.
func (v *View) Focus() {}

// Show lets the page draw, or stops it.
func (v *View) Show(yes bool) error {
	if v.guest == nil {
		return nil
	}
	return v.guest.show(yes)
}

// Call uses a method of the DevTools protocol, in the page or in the session of one of
// its frames. Pages know nothing of it.
func (v *View) Call(session, method, asked string, done func(result string, err error)) {
	if session == "" {
		session = v.page
	}
	v.peer.send(session, method, json.RawMessage(asked), func(result json.RawMessage, err error) {
		v.peer.work.add(func() { done(string(result), err) })
	})
}

// On listens to an event of the DevTools protocol.
func (v *View) On(event string, happened func(session, params string)) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.listeners[event] = append(v.listeners[event], happened)
	return nil
}
