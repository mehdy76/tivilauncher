package phone

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestWhatAPlayerSays(t *testing.T) {
	for _, good := range []string{`{"do":"down","what":"left"}`, `{"do":"up","what":"ok"}`, `{"do":"choose","what":"snake"}`} {
		if _, err := parsePlay([]byte(good)); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for _, bad := range []string{
		``, `{}`, `[]`, `{"do":"down"}`, `{"do":"down","what":"power"}`, `{"do":"choose","what":"../x"}`, `{"do":"choose","what":""}`,
		`{"do":"join","what":"left"}`, `{"do":"leave"}`, `{"do":"down","what":"left","player":2}`,
	} {
		if _, err := parsePlay([]byte(bad)); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

func TestPlayersTakeSeats(t *testing.T) {
	var mu sync.Mutex
	var did []string
	s := testService(t, &fakeHost{})
	s.host.Play = func(p Play) error {
		mu.Lock()
		defer mu.Unlock()
		did = append(did, strings.TrimSpace(fmt.Sprintf("%d %s %s", p.Player, p.Do, p.What))+fmt.Sprint(" ", p.Players))
		return nil
	}
	s.host.Game = func() any { return map[string]string{"id": "snake"} }
	server := httptest.NewServer(nil)
	t.Cleanup(server.Close)
	server.Config.Handler = s.handler(strings.TrimPrefix(server.URL, "http://"))
	dial := func(origin, cookie string) (*websocket.Conn, error) {
		header := http.Header{"Origin": {origin}, "Cookie": {cookieName + "=" + cookie}}
		conn, response, err := websocket.Dial(t.Context(), server.URL+"/play", &websocket.DialOptions{HTTPHeader: header})
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if conn != nil {
			t.Cleanup(func() { _ = conn.CloseNow() })
		}
		return conn, err
	}
	if _, err := dial("https://evil.example", s.token); err == nil {
		t.Error("another site plays")
	}
	if _, err := dial(server.URL, "x"); err == nil {
		t.Error("a phone that is not paired plays")
	}
	sit := func(want int) *websocket.Conn {
		t.Helper()
		conn, err := dial(server.URL, s.token)
		if err != nil {
			t.Fatal(err)
		}
		var told struct {
			Player int
			Game   struct{ ID string }
		}
		if err := wsjson.Read(t.Context(), conn, &told); err != nil || told.Player != want || told.Game.ID != "snake" {
			t.Fatalf("told %+v, want the seat %d: %v", told, want, err)
		}
		return conn
	}
	// What a phone says comes in order, but not before what another one does.
	until := func(want ...string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			mu.Lock()
			got := slices.Clone(did)
			mu.Unlock()
			if slices.Equal(got, want) {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("did %q, want %q", got, want)
			}
		}
	}
	first := sit(1)
	sit(2)
	say(t, first, `{"do":"down","what":"left"}`)
	until("1 join [1]", "2 join [1 2]", "1 down left [1 2]")
	_ = first.CloseNow()
	until("1 join [1]", "2 join [1 2]", "1 down left [1 2]", "1 leave [2]")
	// The seat is free again, and a fifth phone has none.
	again := sit(1)
	sit(3)
	sit(4)
	say(t, sit(0), `{"do":"down","what":"ok"}`)
	say(t, again, `{"do":"power"}`)
	if !closed(t, again) {
		t.Error("nonsense is taken")
	}
	until("1 join [1]", "2 join [1 2]", "1 down left [1 2]", "1 leave [2]", "1 join [1 2]", "3 join [1 2 3]", "4 join [1 2 3 4]", "1 leave [2 3 4]")
}
