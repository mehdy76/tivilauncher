package main

import (
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"tivilauncher/internal/browser"
)

// fakePage is a window without a browser. Its script answers what a test chooses.
type fakePage struct {
	address string
	history int
	answers map[string]string // to a call of our script, by its start
	calls   []string
	closed  bool
	lent    bool // the page has the keyboard
}

func (p *fakePage) Navigate(address string) { p.address = address; p.history++ }
func (p *fakePage) Reload()                 { p.calls = append(p.calls, "reload") }
func (p *fakePage) Forward()                {}
func (p *fakePage) SetZoom(int)             {}
func (p *fakePage) Lend()                   { p.lent = true }
func (p *fakePage) Reclaim()                { p.lent = false }
func (p *fakePage) Scale() float64          { return 1.5 }
func (p *fakePage) Show(bool)               {}
func (p *fakePage) Close()                  { p.closed = true }
func (p *fakePage) State() (string, string, bool, bool) {
	return "Title", p.address, p.history > 0, false
}
func (p *fakePage) Back() bool {
	p.history--
	return p.history >= 0
}

func (p *fakePage) send(_, method, args string, done func(string, error)) {
	var in struct {
		Expression string  `json:"expression"`
		Type       string  `json:"type"`
		X          float64 `json:"x"`
	}
	_ = json.Unmarshal([]byte(args), &in)
	switch method {
	case "Page.getFrameTree":
		done(`{"frameTree":{"frame":{"id":"main"}}}`, nil)
	case "Page.createIsolatedWorld":
		done(`{"executionContextId":7}`, nil)
	case "Runtime.evaluate":
		value := "null"
		if strings.HasPrefix(in.Expression, "tv.") {
			p.calls = append(p.calls, in.Expression)
			for start, answer := range p.answers {
				if strings.HasPrefix(in.Expression, start) {
					value = answer
				}
			}
		}
		done(`{"result":{"value":`+value+`}}`, nil)
	default:
		p.calls = append(p.calls, strings.TrimSpace(method+" "+in.Type))
		done("{}", nil)
	}
}

func newTestDriver(t *testing.T) (*driver, *fakePage) {
	p := &fakePage{address: "https://example.com/", answers: map[string]string{}}
	d := newDriver(request{url: p.address}, t.TempDir(), slog.New(slog.DiscardHandler))
	d.page, d.tools, d.overlay = p, newDevtools("", p.send), newOverlay(nil, nil)
	d.start()
	p.calls = nil
	return d, p
}

func tap(d *driver, name string) { d.key(name, false, false); d.key(name, false, true) }

func TestOKClicksWhereTheScriptSays(t *testing.T) {
	d, p := newTestDriver(t)
	p.answers["tv.ok"] = `{"did":"click","x":10,"y":20}`
	tap(d, keyEnter)
	want := []string{"Input.dispatchMouseEvent mouseMoved", "Input.dispatchMouseEvent mousePressed", "Input.dispatchMouseEvent mouseReleased"}
	if i := slices.Index(p.calls, want[0]); i < 0 || !slices.Equal(p.calls[i:i+3], want) {
		t.Errorf("calls = %q", p.calls)
	}
	if p.lent {
		t.Error("the next keys go to the page")
	}
}

func TestRestReachesEveryFrame(t *testing.T) {
	d, p := newTestDriver(t)
	entered := []string{}
	d.tools.sessions["far"] = "other"
	d.tools.send = func(session, method, args string, done func(string, error)) {
		switch {
		case method == "Page.getFrameTree" && session == "":
			done(`{"frameTree":{"frame":{"id":"main"},"childFrames":[{"frame":{"id":"near"}},{"frame":{"id":"far"}}]}}`, nil)
		case method == "Page.getFrameTree":
			done(`{"frameTree":{"frame":{"id":"far"},"childFrames":[{"frame":{"id":"inner"}}]}}`, nil)
		case method == "Page.createIsolatedWorld":
			var in struct {
				ID string `json:"frameId"`
			}
			_ = json.Unmarshal([]byte(args), &in)
			entered = append(entered, in.ID+"@"+session)
			done(`{"executionContextId":7}`, nil)
		default:
			p.send(session, method, args, done)
		}
	}
	d.rest(true)
	if want := []string{"main@", "near@", "far@other", "inner@other"}; !slices.Equal(entered, want) {
		t.Errorf("frames = %q", entered)
	}
	if want := slices.Repeat([]string{"tv.rest(true)"}, 4); !slices.Equal(p.calls, want) {
		t.Errorf("calls = %q", p.calls)
	}
}

func TestBackGoesBackThenCloses(t *testing.T) {
	d, p := newTestDriver(t)
	p.history = 1
	if tap(d, keyEscape); p.closed {
		t.Fatal("closed too early")
	}
	if tap(d, keyEscape); !p.closed {
		t.Error("nothing to go back to, and still open")
	}
}

func TestBackReturnsToTheFeed(t *testing.T) {
	d, p := newTestDriver(t)
	p.history = 1
	p.answers["tv.press"], p.answers["tv.back"] = `{"did":"aside"}`, `{"did":"moved"}`
	tap(d, "ArrowRight")
	if tap(d, keyEscape); p.history != 1 || p.closed || !slices.Contains(p.calls, "tv.back()") {
		t.Fatalf("the page was left: %q", p.calls)
	}
	p.calls = nil
	if tap(d, keyEscape); p.history != 0 || slices.Contains(p.calls, "tv.back()") {
		t.Errorf("still in the page: %q", p.calls)
	}
}

func TestFeedSaysItsKeysOnce(t *testing.T) {
	d, p := newTestDriver(t)
	p.answers["tv.press"] = `{"did":"feed"}`
	if tap(d, "ArrowDown"); d.scene.Bar.Note != "feed" {
		t.Errorf("bar = %+v", d.scene.Bar)
	}
	d.scene.Bar = bar{}
	if tap(d, "ArrowDown"); d.scene.Bar.Note != "" {
		t.Error("said again")
	}
}

func TestError(t *testing.T) {
	d, p := newTestDriver(t)
	const wrong = "https://wrong.example/"
	d.address.Store(wrong)
	d.starting(wrong)
	d.completed("certificate")
	if d.scene.Show != showError || d.scene.Label != "wrong.example" {
		t.Fatalf("scene = %+v", d.scene)
	}
	d.starting(wrong) // the browser tries again by itself
	if d.completed(givenUp); d.scene.Show != showError {
		t.Error("the error has gone")
	}
	// The page before is still there.
	if d.chosen(order{Do: "close"}); d.scene.Show != showNothing || p.closed || p.history != 0 {
		t.Errorf("scene %+v, closed %v", d.scene, p.closed)
	}
}

func TestOrdersForTheLauncher(t *testing.T) {
	d, p := newTestDriver(t)
	d.chosen(order{Do: browser.Pin})
	d.chosen(order{Do: browser.Allow})
	p.address = "http://127.0.0.1/"
	d.chosen(order{Do: browser.Pin})
	pages, err := browser.LoadPages(d.dataDir)
	if err != nil || len(pages.Orders) != 2 || pages.Orders[0].Do != browser.Pin || pages.Orders[0].URL != "https://example.com/" {
		t.Errorf("orders = %+v, %v", pages.Orders, err)
	}
	if d.blocking.Load() || !slices.Contains(p.calls, "reload") {
		t.Error("the advertisements of the site are still blocked")
	}
}

func TestDialog(t *testing.T) {
	d, _ := newTestDriver(t)
	var got []any
	d.question("prompt", "Name?", "Bob", func(ok bool, value string) { got = []any{ok, value} })
	if d.scene.Show != showDialog || d.scene.Page.Host != "example.com" {
		t.Errorf("scene = %+v", d.scene)
	}
	if d.chosen(order{Do: "accept", Value: "Ann"}); len(got) != 2 || got[0] != true || got[1] != "Ann" {
		t.Errorf("answer = %v", got)
	}
}

func TestBlocks(t *testing.T) {
	d, _ := newTestDriver(t)
	d.address.Store("https://news.example/")
	const ad = "https://securepubads.g.doubleclick.net/tag/js/gpt.js"
	if !d.blocks(ad) || d.blocks("https://news.example/app.js") || !d.blocks("http://localhost:11434/") {
		t.Error("wrong choice")
	}
	d.blocking.Store(false)
	if d.blocks(ad) || !d.blocks("http://localhost:11434/") {
		t.Error("the programs of this PC are never for pages")
	}
}

func TestOverlay(t *testing.T) {
	var got []order
	o := newOverlay(nil, func(one order) { got = append(got, one) })
	o.set(scene{Show: showMenu})
	o.press("ArrowDown", false)
	w := httptest.NewRecorder()
	o.ServeHTTP(w, httptest.NewRequest("GET", pathNext+"?scene=0&key=0", nil))
	var answer struct {
		Number int   `json:"number"`
		Scene  scene `json:"scene"`
		Keys   []key `json:"keys"`
	}
	if err := json.NewDecoder(w.Body).Decode(&answer); err != nil || answer.Number != 1 || answer.Scene.Show != showMenu || len(answer.Keys) != 1 {
		t.Errorf("%+v, %v", answer, err)
	}
	for body, code := range map[string]int{`{"do":"reload"}`: 204, `nonsense`: 400} {
		w := httptest.NewRecorder()
		if o.ServeHTTP(w, httptest.NewRequest("POST", pathOrder, strings.NewReader(body))); w.Code != code {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	w = httptest.NewRecorder()
	if o.ServeHTTP(w, httptest.NewRequest("GET", pathOrder, nil)); w.Code != 400 || len(got) != 1 {
		t.Errorf("%d, orders %v", w.Code, got)
	}
}
