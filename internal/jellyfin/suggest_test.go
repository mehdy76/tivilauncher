package jellyfin

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"tivilauncher/internal/source"
)

func idea(n int) string { return strings.Repeat("a", 31) + fmt.Sprint(n) }

func titles(items []Item) (list []string) {
	for _, item := range items {
		list = append(list, item.Title)
	}
	return list
}

func TestSuggested(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeServer{}
		s, _ := start(t, f, &memory{[]byte(`{"token":"token","userId":"` + userID + `","deviceId":"d"}`)})
		suggested := func(want string) {
			t.Helper()
			items := expect(t, s, source.StatusReady).Items
			if got := fmt.Sprint(titles(items.Suggested)); got != want || len(items.Resume) != 1 || len(items.Latest) != 2 {
				t.Errorf("suggested %s, not %s, with %d and %d others", got, want, len(items.Resume), len(items.Latest))
			}
		}
		// A server without any still gives the other rows, and is asked again.
		suggested("[]")
		f.set(func() { f.advises = true })
		f.pass(refreshInterval)
		// Without what is watched.
		suggested("[Old film Other show]")
		if f.asked.Get("userId") != userID || f.asked.Get("limit") != "20" {
			t.Errorf("asked %v", f.asked)
		}
		if item, ok := s.Find(old); !ok || item.Title != "Old film" {
			t.Error("a suggestion cannot be played")
		}
		// The row does not change every five minutes.
		f.set(func() { f.films = true })
		f.pass(suggestTime - refreshInterval)
		suggested("[Old film Other show]")
		if f.advised != 1 {
			t.Errorf("asked %d times", f.advised)
		}
		// The best film of each reason comes first; what can be resumed has its own row.
		f.pass(2 * refreshInterval)
		suggested("[A1 B1 A2 Old film Other show]")
		// The last ones stay when there are no longer any.
		f.set(func() { f.films, f.advises = false, false })
		f.pass(suggestTime + time.Hour)
		suggested("[A1 B1 A2 Old film Other show]")
	})
}
