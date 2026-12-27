package jellyfin

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"tivilauncher/internal/source"
)

func TestTitles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeServer{}
		s, _ := start(t, f, &memory{[]byte(`{"token":"token","userId":"` + userID + `","deviceId":"d"}`)})
		expect(t, s, source.StatusReady)
		titles, err := s.Titles(t.Context())
		if err != nil || !slices.Contains(titles, "Old film") || !slices.Contains(titles, "Seen show") {
			t.Errorf("%q, %v", titles, err)
		}
		s.SignOut()
		if _, err := s.Titles(t.Context()); !errors.Is(err, source.ErrSignedOut) {
			t.Error(err)
		}
	})
}
