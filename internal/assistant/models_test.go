package assistant

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestDownloadedAndPull(t *testing.T) {
	pulled := ""
	s := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_, _ = io.WriteString(w, `{"models":[{"name":"b:1"},{"name":"search:1","capabilities":["embedding"]},{"name":"a:1","capabilities":["completion","tools"]}]}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		pulled = r.URL.Path + string(body)
		_, _ = io.WriteString(w, `{"status":"success"}`)
	})
	// One that only makes vectors cannot answer.
	if got, err := Downloaded(t.Context(), s.URL); err != nil || !slices.Equal(got, []string{"a:1", "b:1"}) {
		t.Errorf("got %q, %v", got, err)
	}
	if err := Pull(t.Context(), s.URL, "a:1", func(int64, int64) {}); err != nil || !strings.HasPrefix(pulled, "/api/pull") || !strings.Contains(pulled, `"a:1"`) {
		t.Errorf("asked %q, %v", pulled, err)
	}
	if Pull(t.Context(), s.URL, "a model", nil) == nil {
		t.Error("took a wrong name")
	}
}

func TestListen(t *testing.T) {
	for base, want := range map[string]string{DefaultOllamaAddress: "", "http://127.0.0.1:9999": "127.0.0.1:9999"} {
		if got := listen(base); got != want {
			t.Errorf("%s gave %q", base, got)
		}
	}
}
