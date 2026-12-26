package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestServer(t *testing.T) {
	closed, clicks := 0, 0
	dist := fstest.MapFS{"player.html": {Data: []byte("page")}}
	s := &server{host: "localhost:1", token: "secret", close: func() { closed++ }, click: func(x, y float64) { clicks++ }, files: http.FileServerFS(dist)}
	for _, test := range []struct {
		method, host, path, token string
		status, closed            int
	}{
		{"GET", "localhost:1", "/player.html", "", 200, 0},
		{"GET", "evil.example", "/player.html", "", 403, 0},
		{"POST", "localhost:1", "/close", "", 403, 0},
		{"POST", "localhost:1", "/close", "wrong", 403, 0},
		{"GET", "localhost:1", "/close", "secret", 403, 0},
		{"POST", "evil.example", "/close", "secret", 403, 0},
		{"POST", "localhost:1", "/click?x=0.5&y=0.5", "wrong", 403, 0},
		{"POST", "localhost:1", "/click?x=0.5&y=NaN", "secret", 400, 0},
		{"POST", "localhost:1", "/click?x=2&y=0.5", "secret", 400, 0},
		{"POST", "localhost:1", "/click?x=0.5&y=0.5", "secret", 204, 0},
		{"POST", "localhost:1", "/close", "secret", 204, 1},
	} {
		r := httptest.NewRequest(test.method, "http://"+test.host+test.path, nil)
		r.Header.Set("X-Token", test.token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != test.status || closed != test.closed {
			t.Errorf("%+v: status %d, closed %d", test, w.Code, closed)
		}
		if test.status == 200 && w.Header().Get("Content-Security-Policy") != policy {
			t.Error("no content policy")
		}
	}
	if clicks != 1 {
		t.Errorf("%d clicks", clicks)
	}
}

func TestMedia(t *testing.T) {
	for _, test := range []struct {
		channel, video, clip, query string // no query when refused
	}{
		{"kodi", "", "", "channel=kodi"},
		{"", "123", "", "video=123"},
		{"", "", "Good-clip_1", "clip=Good-clip_1"},
		{"", "", "", ""},
		{"kodi", "123", "", ""},
		{"", "123", "x", ""},
		{"Kodi", "", "", ""},
		{"", "v123", "", ""},
		{"", "", "a&parent=evil", ""},
		{"kodi", "v1", "", ""},
	} {
		page, err := media(test.channel, test.video, test.clip)
		if page.Encode() != test.query || (err == nil) != (test.query != "") {
			t.Errorf("%+v: %q, %v", test, page.Encode(), err)
		}
	}
}
