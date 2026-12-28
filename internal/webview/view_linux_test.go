package webview

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"
	"time"
)

func next[T any](t *testing.T, from <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-from:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("nothing: %s", what)
		panic("")
	}
}

func TestPrepare(t *testing.T) {
	_, f, _ := joined(t, Options{Script: "noPrint"})
	f.mu.Lock()
	asked := slices.Clone(f.asked)
	f.mu.Unlock()
	last := -1
	for _, method := range []string{"Browser.setDownloadBehavior", "Target.attachToTarget", "Fetch.enable", "Page.enable", "Target.setDiscoverTargets"} {
		i := indexOf(asked, method)
		if i <= last {
			t.Fatalf("%s is number %d, after %d", method, i, last)
		}
		last = i
	}
	if i := indexOf(asked, "Page.navigate"); i >= 0 {
		t.Error("a page opened before the protections")
	}
	if m := f.wait(t, "Fetch.enable", 1); m.Session != "" || m.get("handleAuthRequests") != true {
		t.Errorf("Fetch.enable: %+v", m)
	}
	if m := f.wait(t, "Browser.setDownloadBehavior", 1); m.get("behavior") != "deny" {
		t.Error("downloads are not refused")
	}
	if got := len(f.all("Browser.setPermission")); got != len(refusals) {
		t.Errorf("%d permissions refused", got)
	}
	scripts := f.all("Page.addScriptToEvaluateOnNewDocument")
	if len(scripts) != 3 || scripts[0].get("worldName") != guardWorld || scripts[1].get("source") != openScript || scripts[2].get("source") != "noPrint" || scripts[2].get("worldName") != nil {
		t.Errorf("scripts: %v", scripts)
	}
}

func TestRequests(t *testing.T) {
	type start struct {
		address string
		inner   bool
	}
	starts, done := make(chan start, 8), make(chan Status, 8)
	_, f, _ := joined(t, Options{Events: Events{
		Starting: func(address string, inner bool) bool {
			starts <- start{address, inner}
			return !strings.HasPrefix(address, "http://localhost")
		},
		Request:   func(address string) bool { return strings.Contains(address, "/ad.js") },
		Completed: func(s Status) { done <- s },
	}})
	ask := func(session, id, address, kind, frame string) {
		f.tell(session, "Fetch.requestPaused", params{"requestId": id, "networkId": "N" + id, "request": params{"url": address}, "resourceType": kind, "frameId": frame})
	}
	ask("", "1", "https://a.example/", "Document", pageFrame)
	if got := next(t, starts, "start"); got != (start{"https://a.example/", false}) {
		t.Errorf("start: %v", got)
	}
	if m := f.wait(t, "Fetch.continueRequest", 1); m.get("requestId") != "1" {
		t.Errorf("not let go: %s", m.Params)
	}
	ask("", "2", "https://a.example/ad.js", "Script", pageFrame)
	if m := f.wait(t, "Fetch.failRequest", 1); m.get("requestId") != "2" || m.get("errorReason") != "BlockedByClient" {
		t.Errorf("not blocked: %s", m.Params)
	}
	ask("", "3", "http://localhost:1/", "Document", "INNER")
	if m := f.wait(t, "Fetch.failRequest", 2); m.get("requestId") != "3" || !next(t, starts, "frame").inner {
		t.Errorf("a frame on this PC: %s", m.Params)
	}
	// Frames of other sites and workers wait for us, each for its own guards.
	f.tell(guardSession, "Target.attachedToTarget", params{"sessionId": "S2", "targetInfo": params{"type": "iframe", "targetId": "INNER"}})
	f.tell("S2", "Target.attachedToTarget", params{"sessionId": "S3", "targetInfo": params{"type": "worker"}})
	f.tell("", "Target.attachedToTarget", params{"sessionId": "S4", "targetInfo": params{"type": "service_worker"}})
	for i, session := range []string{"S2", "S3", "S4"} {
		if m := f.wait(t, "Runtime.runIfWaitingForDebugger", i+1); m.Session != session {
			t.Errorf("%s started", m.Session)
		}
	}
	if m := f.wait(t, "Page.addScriptToEvaluateOnNewDocument", 3); m.Session != "S2" {
		t.Errorf("the frame has no guard: %q", m.Session)
	}
	if n := len(f.all("Fetch.enable")); n != 1 {
		t.Errorf("each request is asked about %d times", n)
	}
	ask("", "4", "https://a.example/ad.js", "Script", "WORKER")
	if m := f.wait(t, "Fetch.failRequest", 3); m.get("requestId") != "4" {
		t.Errorf("a worker: %s", m.Params)
	}
	f.tell("", "Fetch.authRequired", params{"requestId": "5"})
	if m := f.wait(t, "Fetch.continueWithAuth", 1); m.Session != "" || !strings.Contains(string(m.Params), "CancelAuth") {
		t.Errorf("a password: %s", m.Params)
	}

	f.tell(guardSession, "Page.frameNavigated", params{"frame": params{"id": pageFrame, "url": "https://a.example/", "loaderId": "N1"}})
	f.tell(guardSession, "Page.frameStoppedLoading", params{"frameId": "INNER"})
	f.tell(guardSession, "Page.frameStoppedLoading", params{"frameId": pageFrame})
	if got := next(t, done, "completed"); got != StatusOK {
		t.Errorf("status %d", got)
	}
	// What fails, and an error page that is no page.
	ask("", "6", "https://b.example/", "Document", pageFrame)
	next(t, starts, "start")
	f.tell(guardSession, "Network.loadingFailed", params{"requestId": "N6", "errorText": "net::ERR_CERT_DATE_INVALID"})
	f.tell(guardSession, "Page.frameNavigated", params{"frame": params{"id": pageFrame, "url": "chrome-error://chromewebdata/", "unreachableUrl": "https://b.example/", "loaderId": "X"}})
	f.tell(guardSession, "Page.frameStoppedLoading", params{"frameId": pageFrame})
	if got := next(t, done, "failed"); got != StatusCertFirst {
		t.Errorf("status %d", got)
	}
	// Kept by the browser: no request.
	f.tell(guardSession, "Page.frameNavigated", params{"type": "BackForwardCacheRestore", "frame": params{"id": pageFrame, "url": "https://a.example/", "loaderId": "N1"}})
	if got := next(t, starts, "restored"); got.address != "https://a.example/" || next(t, done, "whole") != StatusOK {
		t.Errorf("restored: %v", got)
	}
	f.tell(guardSession, "Page.frameNavigated", params{"frame": params{"id": pageFrame, "url": "http://localhost/", "loaderId": "Z"}})
	if m := f.wait(t, "Page.navigate", 1); m.get("url") != firstPage {
		t.Errorf("a refused page stays: %s", m.Params)
	}
	select {
	case s := <-done:
		t.Errorf("completed again: %d", s)
	default:
	}
}

func TestStatuses(t *testing.T) {
	for text, want := range map[string]Status{
		"net::ERR_CERT_AUTHORITY_INVALID": StatusCertFirst, "net::ERR_ABORTED": StatusCanceled, "net::ERR_BLOCKED_BY_CLIENT": StatusCanceled,
		"net::ERR_INTERNET_DISCONNECTED": StatusOffline, "net::ERR_NAME_NOT_RESOLVED": StatusNotFound,
		"net::ERR_CONNECTION_TIMED_OUT": StatusTimeout, "net::ERR_CONNECTION_REFUSED": statusFailed,
	} {
		if got := statusOf(text); got != want {
			t.Errorf("%s: %d, want %d", text, got, want)
		}
	}
}

func TestEvents(t *testing.T) {
	said := make(chan string, 16)
	say := func(what string) func() { return func() { said <- what } }
	v, f, end := joined(t, Options{Events: Events{
		Changed: say("changed"), Download: say("download"), Menu: say("menu"),
		NewWindow:  func(address string) { said <- address },
		FullScreen: func(on bool) { said <- map[bool]string{true: "full", false: "whole"}[on] },
		Dialog: func(kind DialogKind, message, value string, answer func(bool, string)) {
			said <- message + value
			answer(true, "me")
			answer(false, "") // once only
		},
		Crashed: func(gone bool) { said <- map[bool]string{true: "gone", false: "crashed"}[gone] },
	}})
	expect := func(want string) {
		t.Helper()
		if got := next(t, said, want); got != want {
			t.Errorf("%q instead of %q", got, want)
		}
	}
	f.mu.Lock()
	f.history = history{Index: 1, Entries: []entry{{1, firstPage, ""}, {2, "https://a.example/", "A"}, {3, "https://a.example/b", "B"}}}
	f.mu.Unlock()
	f.tell("", "Target.targetInfoChanged", params{"targetInfo": params{"type": "page"}})
	expect("changed")
	if v.Address() != "https://a.example/" || v.Title() != "A" || v.CanBack() || !v.CanForward() {
		t.Errorf("history: %+v", v.now())
	}
	v.Back()
	v.Forward()
	if m := f.wait(t, "Page.navigateToHistoryEntry", 1); m.get("entryId") != 3.0 {
		t.Errorf("went to %s", m.Params)
	}

	f.tell(guardSession, "Page.windowOpen", params{"url": "https://c.example/"})
	expect("https://c.example/")
	f.tell("", "Target.targetCreated", params{"targetInfo": params{"type": "page", "targetId": "P2"}})
	if m := f.wait(t, "Target.closeTarget", 1); m.get("targetId") != "P2" {
		t.Errorf("closed %s", m.Params)
	}
	f.tell("", "Target.targetDestroyed", params{"targetId": "other"})
	f.tell("", "Target.targetDestroyed", params{"targetId": "P2"})
	f.wait(t, "Page.bringToFront", 1)
	f.tell("", "Browser.downloadWillBegin", params{})
	expect("download")
	for _, word := range []string{"full", "whole", "menu"} {
		f.tell(guardSession, "Runtime.bindingCalled", params{"name": guardBinding, "payload": word})
		expect(word)
	}
	f.tell(guardSession, "Page.javascriptDialogOpening", params{"type": "prompt", "message": "Who?", "defaultPrompt": "you"})
	expect("Who?you")
	if m := f.wait(t, "Page.handleJavaScriptDialog", 1); m.get("accept") != true || m.get("promptText") != "me" {
		t.Errorf("answer: %s", m.Params)
	}
	f.tell(guardSession, "Page.javascriptDialogOpening", params{"type": "beforeunload"})
	if m := f.wait(t, "Page.handleJavaScriptDialog", 2); m.get("accept") != true {
		t.Error("a page may keep the user")
	}
	f.tell(guardSession, "Inspector.targetCrashed", params{})
	expect("crashed")
	_ = end.Close()
	expect("gone")
	if err := v.Navigate("https://a.example/"); !errors.Is(err, errGone) {
		t.Errorf("without a browser: %v", err)
	}
	v.Call("", "Page.getFrameTree", "{}", func(string, error) {}) // no answer to wait for, no crash either
}

func TestCall(t *testing.T) {
	v, f, _ := joined(t, Options{})
	heard := make(chan string, 4)
	if err := v.On("Target.attachedToTarget", func(session, event string) { heard <- session + event }); err != nil {
		t.Fatal(err)
	}
	f.answers["Runtime.evaluate"] = func(m message) any {
		if m.Session == "S9" {
			return errors.New("Cannot find context with specified id")
		}
		return params{"in": m.Session}
	}
	answers := make(chan string, 2)
	take := func(result string, err error) {
		if err != nil {
			result = err.Error()
		}
		answers <- result
	}
	v.Call("", "Runtime.evaluate", `{"expression":"1"}`, take)
	if got := next(t, answers, "answer"); got != `{"in":"PAGE"}` {
		t.Errorf("answer %s", got)
	}
	v.Call("S9", "Runtime.evaluate", `{}`, take)
	if got := next(t, answers, "error"); !strings.Contains(got, "ontext") { // what devtools.go looks for
		t.Errorf("error %s", got)
	}
	// Those of the guard are its own.
	f.tell(guardSession, "Target.attachedToTarget", params{"sessionId": "G2", "targetInfo": params{"type": "iframe"}})
	f.tell(pageSession, "Target.attachedToTarget", params{"sessionId": "S9", "targetInfo": params{"type": "iframe"}})
	if got := next(t, heard, "frame"); !strings.HasPrefix(got, "{") || !strings.Contains(got, "S9") {
		t.Errorf("heard %s", got)
	}
}

func TestLayAndZoom(t *testing.T) {
	v, f, _ := joined(t, Options{Arguments: densityOption + "1.5"})
	if err := v.Lay(Rect{0, 0, 1920, 1080}, 1); err != nil {
		t.Fatal(err)
	}
	f.wait(t, "Emulation.clearDeviceMetricsOverride", 1)
	if err := v.Lay(Rect{0, 0, 640, 360}, 640/1.5/1280); err != nil { // a corner
		t.Fatal(err)
	}
	if m := f.wait(t, "Emulation.setDeviceMetricsOverride", 1); m.get("width") != 1280.0 || m.get("height") != 720.0 {
		t.Errorf("a corner: %s", m.Params)
	}
}

func TestExtend(t *testing.T) {
	v, f, _ := joined(t, Options{})
	f.answers["Extensions.loadUnpacked"] = func(m message) any { return params{"id": "ours"} }
	f.answers["Extensions.getExtensions"] = func(message) any {
		return params{"extensions": []params{{"id": "old"}, {"id": "ours"}}}
	}
	done := make(chan error, 1)
	v.Extend("/usr/lib/x", func(err error) { done <- err })
	if err := next(t, done, "extension"); err != nil {
		t.Fatal(err)
	}
	if list := f.all("Extensions.uninstall"); len(list) != 1 || list[0].get("id") != "old" {
		t.Errorf("removed %v", list)
	}
}

func TestIcon(t *testing.T) {
	var drawing bytes.Buffer
	if err := png.Encode(&drawing, image.NewRGBA(image.Rect(0, 0, iconSide, iconSide))); err != nil {
		t.Fatal(err)
	}
	drawn := base64.StdEncoding.EncodeToString(drawing.Bytes())
	v, f, _ := joined(t, Options{Events: Events{Request: func(address string) bool { return strings.Contains(address, "blocked") }}})
	f.mu.Lock()
	f.history = history{Index: 1, Entries: []entry{{1, firstPage, ""}, {2, "https://a.example/x", "A"}}}
	f.mu.Unlock()
	v.readHistory()
	for v.Address() != "https://a.example/x" {
		time.Sleep(time.Millisecond)
	}
	f.answers["Page.createIsolatedWorld"] = func(message) any { return params{"executionContextId": 7} }
	f.answers["Runtime.evaluate"] = func(m message) any {
		if strings.Contains(string(m.Params), "createImageBitmap") {
			return params{"result": params{"value": drawn}}
		}
		return params{"result": params{"value": []string{"https://blocked.example/i.png", "file:///etc/passwd"}}}
	}
	f.answers["Network.loadNetworkResource"] = func(message) any {
		return params{"resource": params{"success": true, "stream": "1"}}
	}
	f.answers["IO.read"] = func(message) any { return params{"data": "AAAA", "base64Encoded": true, "eof": true} }
	got := make(chan []byte, 1)
	v.Icon(func(image []byte) { got <- image })
	if image := next(t, got, "icon"); !bytes.Equal(image, drawing.Bytes()) {
		t.Errorf("icon of %d bytes", len(image))
	}
	if list := f.all("Network.loadNetworkResource"); len(list) != 1 || list[0].get("url") != "https://a.example/favicon.ico" {
		t.Errorf("asked for %v", list)
	}
	drawn = "AAAA" // of a page that lies
	v.Icon(func(image []byte) { got <- image })
	if image := next(t, got, "icon"); image != nil {
		t.Error("took what is not an image")
	}
}
