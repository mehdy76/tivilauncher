package main

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestKeysOfOurPage(t *testing.T) {
	d, _ := newTestDriver(t)
	h := pages(d)
	ask := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	if w := ask("GET", pathKeys); w.Code != 200 || !strings.Contains(w.Body.String(), "keydown") {
		t.Errorf("the page: %d", w.Code)
	}
	for _, test := range []struct {
		method, query string
		want, tasks   int
	}{
		{"POST", "name=ArrowLeft&repeat=true&up=false", 204, 1},
		{"POST", "name=Enter&up=true", 204, 1},
		{"POST", "text=" + url.QueryEscape("ê"), 204, 1},
		{"GET", "name=Enter", 400, 0},
		{"POST", "name=F4", 400, 0},
		{"POST", "text=%0A", 400, 0},
		{"POST", "text=%FF", 400, 0},
		{"POST", "text=" + strings.Repeat("a", maxText+1), 400, 0},
	} {
		d.tasks = nil
		if w := ask(test.method, pathKey+"?"+test.query); w.Code != test.want || len(d.tasks) != test.tasks {
			t.Errorf("%s %s: %d, %d tasks", test.method, test.query, w.Code, len(d.tasks))
		}
	}
}
