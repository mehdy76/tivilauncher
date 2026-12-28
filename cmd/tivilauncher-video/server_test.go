package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"tivilauncher/internal/hints"
	"tivilauncher/internal/video"
)

func testServer(b *bench) *server {
	return &server{
		host: "127.0.0.1:1", token: "secret", log: b.log, player: b.player, keys: hints.NewKeys(false), files: http.NotFoundHandler(),
		close: func() {}, focus: func() {}, leave: func() error { return errors.New("no launcher") },
	}
}

func ask(s *server, method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+s.host+path, strings.NewReader(body))
	r.Header.Set("X-Token", s.token)
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func post(s *server, path, body string) *httptest.ResponseRecorder {
	return ask(s, http.MethodPost, path, body, nil)
}

func TestSecurity(t *testing.T) {
	b := newBench(t)
	s := testServer(b)
	called := 0
	s.close = func() { called++ }
	s.focus, s.leave = s.close, func() error { called++; return nil }
	for _, path := range []string{"/state", "/next?after=-1", "/do", "/settings", "/menus", "/keys", "/leave", "/close", "/focus"} {
		const body = `{"do":"pause"}`
		for name, w := range map[string]*httptest.ResponseRecorder{
			"no token":     ask(s, http.MethodPost, path, body, func(r *http.Request) { r.Header.Del("X-Token") }),
			"another one":  ask(s, http.MethodPost, path, body, func(r *http.Request) { r.Header.Set("X-Token", "guess") }),
			"another host": ask(s, http.MethodPost, path, body, func(r *http.Request) { r.Host = "evil.example" }),
			"GET":          ask(s, http.MethodGet, path, "", nil),
		} {
			if w.Code != http.StatusForbidden {
				t.Errorf("%s, %s: %d", path, name, w.Code)
			}
		}
	}
	if called+len(b.player.work) != 0 {
		t.Error("a refused request acted")
	}
	w := ask(s, http.MethodGet, "/video.html", "", nil)
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("%v", w.Header())
	}
}

func TestRequests(t *testing.T) {
	b := newBench(t)
	b.open("Show.S01E01.mkv")
	s := testServer(b)
	for _, test := range []struct {
		path, body string
		want       int
		did        string
	}{
		{"/do", `{"do":"seek","value":30}`, 204, "seek 30 absolute+exact"},
		{"/do", `{"do":"seek","value":-1}`, 400, ""},
		{"/do", `{"do":"","path":"C:\\a.mkv"}`, 400, ""}, // the page opens nothing
		{"/do", `x`, 400, ""},
		{"/menus", `{"bottom":0.4}`, 204, "sub-pos 60|sub-align-x center"},
		{"/menus", `{"bottom":2}`, 400, ""},
		{"/settings", `{"subtitleSize":5}`, 400, ""},
		{"/leave", ``, 503, ""},
		{"/close", ``, 204, ""},
		{"/next?after=x", ``, 400, ""},
	} {
		if w := post(s, test.path, test.body); w.Code != test.want {
			t.Errorf("%s %s: %d", test.path, test.body, w.Code)
		}
		b.work()
		if got := strings.Join(b.last().did, "|"); got != test.did {
			t.Errorf("%s %s: did %q", test.path, test.body, got)
		}
		b.last().did = nil
	}
	var state struct {
		View     View
		Settings video.Settings
	}
	if err := json.Unmarshal(post(s, "/state", "").Body.Bytes(), &state); err != nil || state.View.Title != "Show S01E01" || state.Settings != video.DefaultSettings() {
		t.Errorf("%v, %+v", err, state)
	}
	var next View
	if err := json.Unmarshal(post(s, "/next?after=0", "").Body.Bytes(), &next); err != nil || next.Serial != state.View.Serial {
		t.Errorf("%v, %+v", err, next)
	}
}

func TestParse(t *testing.T) {
	film := filepath.Join(t.TempDir(), "a.mkv")
	r, err := parse([]string{"--path=" + film, "--restart", "--language=en", "--scale=120"})
	if err != nil || r.Path != film || !r.Restart || r.language != "en" || r.scale != 120 {
		t.Errorf("%+v, %v", r, err)
	}
	for _, args := range [][]string{{}, {"--path=a.mkv"}, {"--do=dance"}, {"--do=play", "film"}, {"--do=play", "--data=here"}, {"--what"}} {
		if _, err := parse(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}

func TestReceive(t *testing.T) {
	b := newBench(t)
	b.open("Show.S01E01.mkv")
	b.receive(nil)
	b.receive([]string{"tivilauncher-video.exe", "--do=dance"})
	b.receive([]string{"tivilauncher-video.exe", "--do=pause"})
	b.work()
	b.did("pause true")
}
