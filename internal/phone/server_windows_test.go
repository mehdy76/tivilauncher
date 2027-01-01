package phone

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"tivilauncher/internal/module"
)

const address = "192.168.1.2:8443"

type fakeHost struct {
	pressed []string
	written []string
	heard   []int16
	refuse  error
	done    []string
	picture string
	file    string
	taken   []module.Sent
}

func testService(t *testing.T, f *fakeHost) *Service {
	t.Helper()
	s := New(t.TempDir(), true, "", Host{
		Press: func(name string) error { f.pressed = append(f.pressed, name); return f.refuse },
		Write: func(text string, _ bool) error { f.written = append(f.written, text); return f.refuse },
		Mouse: func(Mouse) error { return f.refuse },
		Play:  func(Play) error { return f.refuse },
		Game:  func() any { return nil },
		Line:  func() Line { return Line{Mode: ModeLine, Value: "bon"} },
		Speak: func(m *Microphone) {
			_ = m.Record(t.Context(), func(piece []int16) { f.heard = append(f.heard, piece...) })
			m.Finish("bonjour", "")
		},
		Changed: func() {},
		Show:    func(module string) any { return map[string]string{"looked": module} },
		Do: func(_ context.Context, name string, argument json.RawMessage) (any, error) {
			f.done = append(f.done, name+" "+string(argument))
			return "", f.refuse
		},
		Give: func(_ context.Context, ticket string) (*os.File, error) {
			if ticket != "known" {
				return nil, errors.New("unknown")
			}
			return os.Open(f.file)
		},
		Take: func(_ context.Context, sent module.Sent) (any, error) {
			data, err := io.ReadAll(sent.Body)
			if err != nil {
				return nil, err
			}
			sent.Body = bytes.NewReader(data)
			f.taken = append(f.taken, sent)
			return map[string]string{"status": "ready"}, f.refuse
		},
		Picture: func(id string) string {
			if id == "known" {
				return f.picture
			}
			return ""
		},
	}, slog.New(slog.DiscardHandler))
	if err := s.loadToken(); err != nil {
		t.Fatal(err)
	}
	return s
}

func send(h http.Handler, method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://"+address+path, strings.NewReader(body))
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func paired(s *Service) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Cookie", cookieName+"="+s.token) }
}

func TestOnlyPairedPhonesGiveOrders(t *testing.T) {
	f := &fakeHost{}
	s := testService(t, f)
	h := s.handler(address)
	for _, path := range []string{"/", "/phone.js", "/pc.js", "/pad.js", "/games.js", "/touch.js", "/words.js", "/look.js", "/theme.js", "/worklet.js", "/phone.css", "/icon.png"} {
		if got := send(h, "GET", path, "", nil).Code; got != 200 {
			t.Errorf("%s: %d", path, got)
		}
	}
	with := paired(s)
	from := func(origin string) func(*http.Request) {
		return func(r *http.Request) { with(r); r.Header.Set("Origin", origin) }
	}
	for _, test := range []struct {
		name, method, path string
		change             func(*http.Request)
		status             int
	}{
		{"no cookie", "POST", "/key/up", nil, 401},
		{"wrong cookie", "POST", "/key/up", func(r *http.Request) { r.Header.Set("Cookie", cookieName+"=x") }, 401},
		{"empty cookie", "POST", "/key/up", func(r *http.Request) { r.Header.Set("Cookie", cookieName+"=") }, 401},
		{"no cookie, text", "POST", "/text", nil, 401},
		{"no cookie, voice", "POST", "/voice/start", nil, 401},
		{"no cookie, line", "GET", "/line", nil, 401},
		{"no cookie, mouse", "GET", "/mouse", nil, 401},
		{"no cookie, game", "GET", "/play", nil, 401},
		{"no cookie, manifest", "GET", "/manifest", nil, 401},
		{"no cookie, TV", "GET", "/tv", nil, 401},
		{"no cookie, action", "POST", "/do/play", nil, 401},
		{"no cookie, picture", "GET", "/picture/known", nil, 401},
		{"another site, action", "POST", "/do/play", from("https://evil.example"), 403},
		{"action without an argument", "POST", "/do/play", with, 400},
		{"no cookie, file", "GET", "/file/known", nil, 401},
		{"no cookie, sending a file", "PUT", "/file", nil, 401},
		{"another site, sending a file", "PUT", "/file", from("https://evil.example"), 403},
		{"unknown file", "GET", "/file/x", with, 404},
		{"unknown picture", "GET", "/picture/x", with, 404},
		{"another host", "POST", "/key/up", func(r *http.Request) { with(r); r.Host = "evil.example" }, 403},
		{"another site", "POST", "/key/up", from("https://evil.example"), 403},
		{"a key not of the remote", "POST", "/key/f22", with, 404},
		{"not a post", "GET", "/key/up", with, 404},
		{"sound without a start", "POST", "/voice/sound", with, 409},
		{"not a text", "POST", "/text", with, 400},
		{"right", "POST", "/key/up", with, 204},
	} {
		if got := send(h, test.method, test.path, "", test.change).Code; got != test.status {
			t.Errorf("%s: %d, want %d", test.name, got, test.status)
		}
	}
	for _, key := range []string{"ok-long", "home-long"} {
		if got := send(h, "POST", "/key/"+key, "", with).Code; got != 204 {
			t.Errorf("%s: %d", key, got)
		}
	}
	if got := send(h, "POST", "/text", `{"text":"é","done":true}`, with).Code; got != 204 {
		t.Errorf("text: %d", got)
	}
	if !slices.Equal(f.pressed, []string{"up", "ok-long", "home-long"}) || !slices.Equal(f.written, []string{"é"}) {
		t.Errorf("pressed %v, written %q", f.pressed, f.written)
	}
	f.refuse = errors.New("not now")
	if got := send(h, "POST", "/key/up", "", with).Code; got != 409 {
		t.Errorf("refused by the launcher: %d", got)
	}
	if err := s.Forget(); err != nil {
		t.Fatal(err)
	}
	if got := send(h, "POST", "/key/up", "", func(r *http.Request) { r.Header.Set("Cookie", cookieName+"=old") }).Code; got != 401 {
		t.Errorf("forgotten: %d", got)
	}
	s.SetEnabled(false)
	if got := send(h, "POST", "/key/up", "", paired(s)).Code; got != 401 {
		t.Errorf("turned off: %d", got)
	}
}

func TestPairing(t *testing.T) {
	s := testService(t, &fakeHost{})
	h := s.handler(address)
	pair := func(code string) *httptest.ResponseRecorder { return send(h, "POST", "/pair", code, nil) }
	// No screen shows a code: an empty one opens nothing.
	if got := pair("").Code; got != 403 {
		t.Errorf("without a code: %d", got)
	}
	s.AllowPairing(true)
	code := s.State().Code
	w := pair(code)
	if w.Code != 204 || len(w.Result().Cookies()) != 1 || !s.State().Paired {
		t.Fatalf("pair: %d, %+v", w.Code, s.State())
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie: %v", cookie)
	}
	if next := s.State().Code; next == code || pair(code).Code != 403 {
		t.Error("the code works twice")
	}
	if got := send(h, "GET", "/manifest", "", paired(s)).Body.String(); !strings.Contains(got, "/#"+s.token) {
		t.Errorf("manifest: %s", got)
	}
	for range maxFailures {
		pair("wrong")
	}
	if got := pair(s.State().Code).Code; got != 429 {
		t.Errorf("after too many wrong codes: %d", got)
	}
	// Somebody guessing does not disconnect the others.
	if got := pair(s.token).Code; got != 204 {
		t.Errorf("installed page: %d", got)
	}
	s.AllowPairing(true)
	if got := pair(s.State().Code).Code; got != 204 {
		t.Errorf("screen opened again: %d", got)
	}
	last := s.State().Code
	s.AllowPairing(false)
	if got := pair(last).Code; got != 403 {
		t.Errorf("screen closed: %d", got)
	}
}

func TestSentence(t *testing.T) {
	f := &fakeHost{}
	s := testService(t, f)
	h := s.handler(address)
	for _, step := range []struct{ path, body string }{
		{"/voice/start", ""}, {"/voice/sound", "\x01\x00\xff\xff"}, {"/voice/sound", "\x02\x00"},
	} {
		if got := send(h, "POST", step.path, step.body, paired(s)).Code; got != 204 {
			t.Fatalf("%s: %d", step.path, got)
		}
	}
	w := send(h, "POST", "/voice/stop", "", paired(s))
	var answer struct{ Text, Code string }
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || answer.Text != "bonjour" || answer.Code != "" {
		t.Errorf("answer %q, %v", w.Body, err)
	}
	if !slices.Equal(f.heard, []int16{1, -1, 2}) {
		t.Errorf("heard %v", f.heard)
	}
	if got := send(h, "POST", "/voice/sound", "\x01\x00", paired(s)).Code; got != 409 {
		t.Errorf("sound after the end: %d", got)
	}
}

// An error would make the launcher say that the microphone does not work.
func TestPhoneOutOfReachEndsTheSentence(t *testing.T) {
	m := newMicrophone()
	data, _ := binary.Append(nil, binary.LittleEndian, make([]int16, 160))
	m.add(data)
	count := 0
	if err := m.Record(t.Context(), func(piece []int16) { count += len(piece) }); err != nil || count != 160 {
		t.Errorf("%d samples, %v", count, err)
	}
}

func TestLineFollowsTheTV(t *testing.T) {
	s := testService(t, &fakeHost{})
	server := httptest.NewServer(nil)
	defer server.Close()
	server.Config.Handler = s.handler(strings.TrimPrefix(server.URL, "http://"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	dial := func(origin string) (*websocket.Conn, error) {
		header := http.Header{"Cookie": {cookieName + "=" + s.token}, "Origin": {origin}}
		conn, response, err := websocket.Dial(ctx, server.URL+"/line", &websocket.DialOptions{HTTPHeader: header})
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		return conn, err
	}
	if _, err := dial("https://evil.example"); err == nil {
		t.Error("another site can read the line")
	}
	conn, err := dial(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.CloseNow() }()
	var line Line
	if err := wsjson.Read(ctx, conn, &line); err != nil || line.Value != "bon" {
		t.Errorf("%+v, %v", line, err)
	}
	if err := s.Forget(); err != nil {
		t.Fatal(err)
	}
	if err := wsjson.Read(ctx, conn, &line); err == nil || ctx.Err() != nil {
		t.Errorf("still connected once forgotten: %v", err)
	}
}

func TestTVOnThePhone(t *testing.T) {
	f := &fakeHost{}
	s := testService(t, f)
	h := s.handler(address)
	if got := strings.TrimSpace(send(h, "GET", "/tv?module=tides", "", paired(s)).Body.String()); got != `{"looked":"tides"}` {
		t.Errorf("TV: %s", got)
	}
	w := send(h, "POST", "/do/play", `{"id":"1"}`, paired(s))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `""` || !slices.Equal(f.done, []string{`play {"id":"1"}`}) {
		t.Errorf("action: %d %s, %q", w.Code, w.Body, f.done)
	}
	f.refuse = errors.New("not now")
	if got := send(h, "POST", "/do/play", `{}`, paired(s)).Code; got != 409 {
		t.Errorf("refused by the launcher: %d", got)
	}
}

func TestPictures(t *testing.T) {
	kind := "image/jpeg"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("the cookie of the phone leaves the PC")
		}
		w.Header().Set("Content-Type", kind)
		_, _ = w.Write([]byte("picture"))
	}))
	defer server.Close()
	s := testService(t, &fakeHost{picture: server.URL})
	h := s.handler(address)
	if w := send(h, "GET", "/picture/known", "", paired(s)); w.Code != 200 || w.Body.String() != "picture" || w.Header().Get("Content-Type") != kind {
		t.Errorf("picture: %d %q", w.Code, w.Body)
	}
	for _, kind = range []string{"text/html", "image/svg+xml"} {
		if got := send(h, "GET", "/picture/known", "", paired(s)).Code; got != 502 {
			t.Errorf("%s: %d", kind, got)
		}
	}
	server.Close()
	if got := send(h, "GET", "/picture/known", "", paired(s)).Code; got != 502 {
		t.Errorf("server off: %d", got)
	}
}
