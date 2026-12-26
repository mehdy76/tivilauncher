package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestServer(t *testing.T) {
	closed := 0
	dist := fstest.MapFS{"player.html": {Data: []byte("page")}}
	s := &server{host: "localhost:1", token: "secret", close: func() { closed++ }, files: http.FileServerFS(dist)}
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
}
