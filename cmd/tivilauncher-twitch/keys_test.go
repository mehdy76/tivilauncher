package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestKeys(t *testing.T) {
	s := &server{keys: newKeys(false)}
	ask := func(known string) string {
		w := httptest.NewRecorder()
		s.onKeys(w, httptest.NewRequest("POST", "/keys?known="+known, nil))
		return strings.TrimSpace(w.Body.String())
	}
	if got := ask(""); got != `"remote"` {
		t.Errorf("at first: %s", got)
	}
	time.AfterFunc(20*time.Millisecond, func() { s.keys.set(true) })
	if got := ask(deviceRemote); got != `"keyboard"` {
		t.Errorf("once typed: %s", got)
	}
}
