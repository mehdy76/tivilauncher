package twitch

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHasRoom(t *testing.T) {
	dir := t.TempDir()
	if !HasRoom(dir) {
		t.Error("a player that does not tell checks by itself")
	}
	for _, test := range []struct {
		playing string
		want    bool
	}{
		{`[]`, false}, // a video or a clip
		{`["a"]`, true},
		{`["a","b","c"]`, true},
		{`["a","b","c","d"]`, false},
		{`?`, true},
	} {
		if err := os.WriteFile(filepath.Join(dir, PlayingFile), []byte(test.playing), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := HasRoom(dir); got != test.want {
			t.Errorf("%s: room %v", test.playing, got)
		}
	}
}

func TestFollowPlaying(t *testing.T) {
	// "kodi" is followed and live, the others are not followed.
	body := `{"data":[{"user_id":"7","user_login":"stranger","user_name":"Stranger","title":"Hi","game_name":"Chess","viewer_count":3}]}`
	status := 0
	answers := map[string]func(*http.Request) reply{
		"/helix/streams": func(*http.Request) reply { return reply{status: status, body: body} },
	}
	signedIn(t, answers, func(t *testing.T, f *fakeTwitch, s *Service) {
		dir := t.TempDir()
		shown := func(logins string) {
			if err := os.WriteFile(filepath.Join(dir, PlayingFile), []byte(logins), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		others := func() string {
			data, _ := os.ReadFile(filepath.Join(dir, OthersFile))
			return string(data)
		}
		open := false
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			s.FollowPlaying(ctx, dir, func() (is bool) { f.set(func() { is = open }); return is })
			close(done)
		}()
		defer func() { cancel(); <-done }()

		shown(`["kodi","stranger","--evil"]`)
		f.pass(time.Minute)
		if n := len(f.requests("/helix/streams")); n != 0 {
			t.Fatalf("%d requests without a player", n)
		}

		f.set(func() { open = true })
		f.pass(playingPoll)
		asked := f.requests("/helix/streams")
		if len(asked) != 1 || !slices.Equal(asked[0]["user_login"], []string{"stranger"}) {
			t.Fatalf("asked %v", asked)
		}
		if got := others(); !strings.Contains(got, `"login":"stranger","name":"Stranger","title":"Hi","game":"Chess","viewers":3`) {
			t.Fatalf("others = %s", got)
		}

		// A minute later, and at once for a new channel.
		f.pass(30 * time.Second)
		if n := len(f.requests("/helix/streams")); n != 1 {
			t.Fatalf("%d requests after 30 s", n)
		}
		f.pass(31 * time.Second)
		if n := len(f.requests("/helix/streams")); n != 2 {
			t.Fatalf("%d requests after a minute", n)
		}
		shown(`["stranger","late","b","c","d","e"]`)
		f.pass(playingPoll)
		if asked = f.requests("/helix/streams"); len(asked) != 3 || len(asked[2]["user_login"]) != maxPlaying {
			t.Fatalf("asked %v", asked)
		}

		// A failure keeps what was known, and does not insist.
		f.set(func() { status = 500 })
		f.pass(70 * time.Second)
		if n := len(f.requests("/helix/streams")); n != 4 || !strings.Contains(others(), "stranger") {
			t.Fatalf("%d requests, others = %s", n, others())
		}

		shown(`["kodi"]`)
		f.pass(playingPoll)
		if got := others(); got != "[]" {
			t.Errorf("others = %s", got)
		}

		shown(`["stranger"]`)
		s.SignOut()
		f.pass(2 * time.Minute)
		if n := len(f.requests("/helix/streams")); n != 4 || others() != "[]" {
			t.Errorf("%d requests once signed out, others = %s", n, others())
		}
	})
}
