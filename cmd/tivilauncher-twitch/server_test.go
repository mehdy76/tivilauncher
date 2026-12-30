package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func testServer(t *testing.T) *server {
	dir := t.TempDir()
	return &server{
		host: "localhost:1", token: "secret", log: slog.New(slog.DiscardHandler), orders: make(chan order, 8),
		files:    http.FileServerFS(fstest.MapFS{"player.html": {Data: []byte("page")}}),
		settings: filepath.Join(dir, "settings.json"), lives: filepath.Join(dir, "lives.json"),
		others: filepath.Join(dir, "others.json"), playing: filepath.Join(dir, "playing.json"),
		close: func() {}, focus: func() {}, click: func(int, float64, float64) {}, confirm: func(int) {}, add: func() error { return nil }, told: func() error { return errors.New("no launcher") }, leave: func() error { return errors.New("no launcher") }, arrange: func([]part) {},
	}
}

// post sends what one of our own pages would.
func post(s *server, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "http://"+s.host+path, strings.NewReader(body))
	r.Header.Set("X-Token", s.token)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestSecurity(t *testing.T) {
	s := testServer(t)
	called := 0
	s.close = func() { called++ }
	s.focus = func() { called++ }
	s.click = func(int, float64, float64) { called++ }
	s.arrange = func([]part) { called++ }
	s.confirm = func(int) { called++ }
	s.add = func() error { called++; return nil }
	s.leave = func() error { return errors.New("no launcher") }
	s.orders <- order{Kind: "channel", Value: "kodi"}
	type call struct {
		method, host, path, token string
		status                    int
	}
	tests := []call{
		{"GET", "localhost:1", "/player.html", "", 200},
		{"GET", "evil.example", "/player.html", "", 403},
		{"GET", "127.0.0.1:1", "/player.html", "", 403},
	}
	for _, path := range []string{"/close", "/focus", "/click?id=1&x=0&y=0", "/confirm?id=1", "/add", "/leave", "/arrange", "/order", "/state", "/settings"} {
		tests = append(tests,
			call{"POST", "localhost:1", path, "", 403},
			call{"POST", "localhost:1", path, "wrong", 403},
			call{"GET", "localhost:1", path, "secret", 403},
			call{"POST", "evil.example", path, "secret", 403},
		)
	}
	for _, test := range tests {
		r := httptest.NewRequest(test.method, "http://"+test.host+test.path, strings.NewReader("{}"))
		r.Header.Set("X-Token", test.token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != test.status {
			t.Errorf("%+v: status %d", test, w.Code)
		}
		if test.status == 200 && w.Header().Get("Content-Security-Policy") != policy {
			t.Error("no content policy")
		}
	}
	if _, err := os.Stat(s.settings); called != 0 || len(s.orders) != 1 || err == nil {
		t.Errorf("a refused request acted: %d calls, %d orders", called, len(s.orders))
	}
	if post(s, "/close", "").Code != 204 || post(s, "/focus", "").Code != 204 || called != 2 {
		t.Errorf("close and focus: %d calls", called)
	}
}

func TestClick(t *testing.T) {
	s := testServer(t)
	var got string
	s.click = func(id int, x, y float64) { got = fmt.Sprint(id, x, y) }
	for _, test := range []struct {
		query, want string // nothing when refused
	}{
		{"id=2&x=0.5&y=0.25", "2 0.5 0.25"},
		{"id=0&x=0&y=1", "0 0 1"},
		{"x=0.5&y=0.5", ""},
		{"id=a&x=0.5&y=0.5", ""},
		{"id=1&y=0.5", ""},
		{"id=1&x=0.5", ""},
		{"id=1&x=NaN&y=0.5", ""},
		{"id=1&x=0.5&y=NaN", ""},
		{"id=1&x=Inf&y=0.5", ""},
		{"id=1&x=-0.1&y=0.5", ""},
		{"id=1&x=0.5&y=1.1", ""},
	} {
		got = ""
		status := 204
		if test.want == "" {
			status = 400
		}
		if w := post(s, "/click?"+test.query, ""); w.Code != status || got != test.want {
			t.Errorf("%s: status %d, %q", test.query, w.Code, got)
		}
	}
}

func TestConfirmAndAdd(t *testing.T) {
	s := testServer(t)
	got := 0
	s.confirm = func(id int) { got = id }
	if w := post(s, "/confirm?id=2", ""); w.Code != 204 || got != 2 {
		t.Errorf("confirm: status %d, stream %d", w.Code, got)
	}
	if w := post(s, "/confirm?id=x", ""); w.Code != 400 {
		t.Errorf("confirm nothing: status %d", w.Code)
	}
	if w := post(s, "/add", ""); w.Code != 204 {
		t.Errorf("add: status %d", w.Code)
	}
	if w := post(s, "/leave", ""); w.Code != 503 {
		t.Errorf("leave without a launcher: status %d", w.Code)
	}
	s.add = func() error { return errors.New("no launcher") }
	if w := post(s, "/add", ""); w.Code != 503 {
		t.Errorf("add without a launcher: status %d", w.Code)
	}
}

func TestArrange(t *testing.T) {
	s := testServer(t)
	var got []part
	s.arrange = func(parts []part) { got = parts }
	one := func(id int, value string, x, y, width, height float64) string {
		return fmt.Sprintf(`{"id":%d,"kind":"channel","value":%q,"x":%v,"y":%v,"width":%v,"height":%v}`, id, value, x, y, width, height)
	}
	many := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = one(i, "kodi", 0, 0, 1, 1)
		}
		return "[" + strings.Join(parts, ",") + "]"
	}
	for _, test := range []struct {
		body  string
		parts int // 0 when refused
	}{
		{many(1), 1},
		{many(maxStreams), maxStreams},
		{many(maxStreams + 1), 0},
		{many(0), 0},
		{"", 0},
		{"null", 0},
		{"{}", 0},
		{"[" + one(1, "kodi", 0, 0, 0.5, 1) + "," + one(1, "kodi", 0.5, 0, 0.5, 1) + "]", 0},
		{"[" + one(1, "Kodi", 0, 0, 1, 1) + "]", 0},
		{"[" + one(1, "a&parent=evil", 0, 0, 1, 1) + "]", 0},
		{`[{"id":1,"kind":"page","value":"kodi","width":1,"height":1}]`, 0},
		{"[" + one(1, "kodi", -0.1, 0, 0.5, 0.5) + "]", 0},
		{"[" + one(1, "kodi", 0, -0.1, 0.5, 0.5) + "]", 0},
		{"[" + one(1, "kodi", 0.6, 0, 0.5, 0.5) + "]", 0},
		{"[" + one(1, "kodi", 0, 0.6, 0.5, 0.5) + "]", 0},
		{"[" + one(1, "kodi", 0, 0, 0, 1) + "]", 0},
		{"[" + one(1, "kodi", 0, 0, 1, -1) + "]", 0},
	} {
		got = nil
		status := 204
		if test.parts == 0 {
			status = 400
		}
		if w := post(s, "/arrange", test.body); w.Code != status || len(got) != test.parts {
			t.Errorf("%s: status %d, %d parts", test.body, w.Code, len(got))
		}
	}
}

func TestOrder(t *testing.T) {
	s := testServer(t)
	s.orders <- order{Kind: "video", Value: "123", Beside: true}
	w := post(s, "/order", "")
	if want := `{"kind":"video","value":"123","beside":true}` + "\n"; w.Code != 200 || w.Body.String() != want {
		t.Errorf("status %d, %q", w.Code, w.Body)
	}
	// A page that leaves does not wait, and gets nothing.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequestWithContext(ctx, "POST", "http://localhost:1/order", nil)
	r.Header.Set("X-Token", s.token)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Body.Len() != 0 {
		t.Errorf("%q", w.Body)
	}
}

func TestState(t *testing.T) {
	for _, test := range []struct {
		file, want string // no file when empty
	}{
		{"", "null"},
		{"{broken", "null"},
		{`{"a": 1}`, `{"a":1}`},
	} {
		s := testServer(t)
		if test.file != "" {
			for _, path := range []string{s.settings, s.lives, s.others} {
				if err := os.WriteFile(path, []byte(test.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		w := post(s, "/state", "")
		if want := `{"lives":` + test.want + `,"others":` + test.want + `,"settings":` + test.want + "}\n"; w.Code != 200 || w.Body.String() != want {
			t.Errorf("%q: status %d, %q", test.file, w.Code, w.Body)
		}
	}
}

func TestSettings(t *testing.T) {
	s := testServer(t)
	full := `"` + strings.Repeat("a", maxBody-2) + `"`
	saved := ""
	for _, test := range []struct {
		body   string
		status int
	}{
		{`{"chat":true}`, 204},
		{"", 400},
		{"{broken", 400},
		{full + " ", 400},
		{full, 204},
	} {
		w := post(s, "/settings", test.body)
		if test.status == 204 {
			saved = test.body
		}
		file, err := os.Open(s.settings)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(file)
		_ = file.Close()
		if err != nil || w.Code != test.status || string(data) != saved {
			t.Errorf("%.20q: status %d, %d bytes saved, %v", test.body, w.Code, len(data), err)
		}
	}
}

func TestParse(t *testing.T) {
	for _, test := range []struct {
		args string
		want request // zero when refused
	}{
		{"--channel=kodi", request{order: order{Kind: "channel", Value: "kodi"}}},
		{"--video 123", request{order: order{Kind: "video", Value: "123"}}},
		{"--clip=Good-clip_1", request{order: order{Kind: "clip", Value: "Good-clip_1"}}},
		{"--channel=kodi --beside", request{order: order{Kind: "channel", Value: "kodi", Beside: true}}},
		{"--channel=kodi --chat=true --windowed", request{order: order{Kind: "channel", Value: "kodi"}, chat: true, windowed: true}},
		{"--channel=kodi --do=full", request{order: order{Kind: "channel", Value: "kodi", Do: "full"}}},
		{"--channel=kodi --do=x", request{}},
		{"--video=123 --do=close", request{}},
		{"", request{}},
		{"--beside", request{}},
		{"--channel=kodi --video=123", request{}},
		{"--video=123 --clip=x", request{}},
		{"--channel=Kodi", request{}},
		{"--video=v123", request{}},
		{"--clip=a&parent=evil", request{}},
		{"--channel=kodi --video=v1", request{}},
		{"--channel=kodi --device=pad", request{order: order{Kind: "channel", Value: "kodi"}, device: "pad"}},
		{"--channel=kodi --chat=maybe", request{}},
		{"--channel=kodi --unknown", request{}},
	} {
		got, err := parse(strings.Fields(test.args))
		ok := test.want != request{}
		if ok {
			test.want.language, test.want.theme = "fr", "velvet" // the defaults
		}
		if (err == nil) != ok || ok && got != test.want {
			t.Errorf("%q: %+v, %v", test.args, got, err)
		}
	}
}

func TestReceive(t *testing.T) {
	s := testServer(t)
	s.orders = make(chan order, 1)
	for _, args := range [][]string{nil, {"player.exe"}, {"player.exe", "--channel=Kodi"}, {"--channel=kodi"}} {
		s.receive(args)
	}
	if len(s.orders) != 0 {
		t.Fatalf("bad arguments gave %+v", <-s.orders)
	}
	// The second one finds the channel full: it is dropped without blocking.
	for _, args := range [][]string{{"player.exe", "--channel=kodi", "--beside"}, {"player.exe", "--video=1"}} {
		s.receive(args)
	}
	got := []order{<-s.orders}
	if want := []order{{Kind: "channel", Value: "kodi", Beside: true}}; !slices.Equal(got, want) || len(s.orders) != 0 {
		t.Errorf("%+v", got)
	}
}

func TestFromTop(t *testing.T) {
	var got []int
	for _, p := range fromTop([]part{{ID: 1}, {ID: 2, Behind: true}, {ID: 3}, {ID: 4}}) {
		got = append(got, p.ID)
	}
	if want := []int{4, 3, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func TestOver(t *testing.T) {
	main := part{ID: 1, Width: 0.7, Height: 1}
	for name, test := range map[string]struct {
		part
		want bool
	}{
		"itself":      {main, false},
		"in a corner": {part{ID: 2, X: 0.4, Y: 0.6, Width: 0.28, Height: 0.28}, true},
		"next to it":  {part{ID: 2, X: 0.6999, Width: 0.3, Height: 0.3}, false},
		"behind it":   {part{ID: 2, Width: 0.7, Height: 1, Behind: true}, false},
	} {
		if got := test.over(main); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestTellsWhatPlays(t *testing.T) {
	s := testServer(t)
	arranged := `[{"id":1,"kind":"channel","value":"zed","width":1,"height":1},
		{"id":2,"kind":"channel","value":"kodi","width":0.5,"height":0.5},
		{"id":3,"kind":"video","value":"12","width":0.5,"height":0.5}]`
	if w := post(s, "/arrange", arranged); w.Code != 204 {
		t.Fatalf("status %d", w.Code)
	}
	if data, err := os.ReadFile(s.playing); err != nil || string(data) != `["zed","kodi"]` {
		t.Errorf("playing = %s, %v", data, err)
	}
}

func TestRest(t *testing.T) {
	s := testServer(t)
	for _, test := range []struct {
		yes  bool
		want string
	}{{true, `"do":"rest"`}, {false, `"do":"wake"`}} {
		if !s.rest(test.yes) {
			t.Fatal("not told")
		}
		if w := post(s, "/order", ""); !strings.Contains(w.Body.String(), test.want) {
			t.Errorf("rest %v: %s", test.yes, w.Body)
		}
	}
	for range cap(s.orders) {
		s.rest(true)
	}
	if s.rest(true) {
		t.Error("said that the page knows, although it is gone")
	}
}
