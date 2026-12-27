package hints

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestKeys(t *testing.T) {
	k := NewKeys(false)
	ask := func(known string) string {
		w := httptest.NewRecorder()
		k.ServeHTTP(w, httptest.NewRequest("POST", "/keys?known="+known, nil))
		return strings.TrimSpace(w.Body.String())
	}
	if got := ask(""); got != `"remote"` {
		t.Errorf("at first: %s", got)
	}
	time.AfterFunc(20*time.Millisecond, func() { k.Set(true) })
	if got := ask(Remote); got != `"keyboard"` {
		t.Errorf("once typed: %s", got)
	}
}
