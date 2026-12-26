package assistant

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPull(t *testing.T) {
	for name, test := range map[string]struct {
		status int
		answer string
		works  bool
	}{
		"success": {200, `{"status":"pulling manifest"}
{"status":"pulling a","total":1000,"completed":400}
{"status":"pulling a","total":1000,"completed":1000}
{"status":"pulling b","total":10,"completed":1}
{"status":"success"}`, true},
		"error":       {200, `{"error":"no space left"}`, false},
		"refused":     {500, `{"error":"no"}`, false},
		"interrupted": {200, `{"status":"pulling a","total":1000,"completed":400}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := server(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if r.URL.Path != "/api/pull" || !strings.Contains(string(body), DefaultOllamaModel) {
					t.Errorf("%s: %s", r.URL.Path, body)
				}
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.answer)
			})
			o, err := NewOllama(s.URL, "")
			if err != nil {
				t.Fatal(err)
			}
			var done, total int64
			err = o.pull(context.Background(), func(d, t int64) { done, total = d, t })
			if (err == nil) != test.works {
				t.Errorf("err = %v", err)
			}
			if test.works && (done != 1000 || total != 1000) {
				t.Errorf("progress = %d of %d", done, total)
			}
		})
	}
}

func TestWaitServerStartsItOnce(t *testing.T) {
	up := false
	s := server(t, func(w http.ResponseWriter, _ *http.Request) {
		if !up {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"models":[]}`)
	})
	o, err := NewOllama(s.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	starts := 0
	start := func(string) error { starts++; up = true; return nil }
	if err := o.waitServer(context.Background(), 0, time.Minute, start); err != nil || starts != 1 {
		t.Errorf("%d starts, %v", starts, err)
	}
	up = false
	nothing := func(string) error { return nil }
	if err := o.waitServer(context.Background(), 0, time.Millisecond, nothing); err == nil {
		t.Error("no error from a server that never answers")
	}
}
