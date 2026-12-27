package phone

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestGestures(t *testing.T) {
	for _, good := range []string{`{"x":2000,"y":-2000}`, `{"w":-120}`, `{"h":1200}`, `{"click":"right"}`, `{"hold":false}`} {
		if _, err := parseGesture([]byte(good)); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	for _, bad := range []string{
		``, `{}`, `[]`, `{"x":2001}`, `{"y":-2001}`, `{"w":1201}`, `{"x":1.5}`, `{"x":"1"}`, `{"x":1,"click":"left"}`,
		`{"click":"middle"}`, `{"hold":true,"w":120}`, `{"x":1,"z":1}`, `{"x":1}{"x":1}`, `{"x":1} 2`,
	} {
		if _, err := parseGesture([]byte(bad)); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

// mouseServer serves a page whose mouse is only written down.
func mouseServer(t *testing.T) (s *Service, dial func(origin string, cookie bool) (*websocket.Conn, error), done func() []Mouse) {
	t.Helper()
	var mu sync.Mutex
	var did []Mouse
	s = testService(t, &fakeHost{})
	s.host.Mouse = func(m Mouse) error {
		mu.Lock()
		defer mu.Unlock()
		did = append(did, m)
		return nil
	}
	server := httptest.NewServer(nil)
	t.Cleanup(server.Close)
	server.Config.Handler = s.handler(strings.TrimPrefix(server.URL, "http://"))
	dial = func(origin string, cookie bool) (*websocket.Conn, error) {
		if origin == "" {
			origin = server.URL
		}
		header := http.Header{"Origin": {origin}}
		if cookie {
			header.Set("Cookie", cookieName+"="+s.token)
		}
		conn, response, err := websocket.Dial(t.Context(), server.URL+"/mouse", &websocket.DialOptions{HTTPHeader: header})
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if conn != nil {
			t.Cleanup(func() { _ = conn.CloseNow() })
		}
		return conn, err
	}
	done = func() []Mouse {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(did)
	}
	return s, dial, done
}

func say(t *testing.T, conn *websocket.Conn, messages ...string) {
	t.Helper()
	for _, m := range messages {
		if err := conn.Write(t.Context(), websocket.MessageText, []byte(m)); err != nil {
			t.Fatal(err)
		}
	}
}

func until(t *testing.T, done func() []Mouse, count int) []Mouse {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); len(done()) < count && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	return done()
}

// closed reports whether the PC hung up.
func closed(t *testing.T, conn *websocket.Conn) bool {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, _, err := conn.Read(ctx)
	return err != nil && ctx.Err() == nil
}

var (
	down = Mouse{Button: "left", Down: true}
	up   = Mouse{Button: "left"}
)

func TestTheMouseIsForPairedPhones(t *testing.T) {
	s, dial, done := mouseServer(t)
	if _, err := dial("", false); err == nil {
		t.Error("connected without being paired")
	}
	if _, err := dial("https://evil.example", true); err == nil {
		t.Error("another site moves the mouse")
	}
	conn, err := dial("", true)
	if err != nil {
		t.Fatal(err)
	}
	say(t, conn, `{"x":3,"y":-4}`, `{"w":120}`, `{"click":"right"}`)
	want := []Mouse{{X: 3, Y: -4}, {Wheel: 120}, {Button: "right", Down: true}, {Button: "right"}}
	if got := until(t, done, len(want)); !slices.Equal(got, want) {
		t.Errorf("did %v", got)
	}
	if err := s.Forget(); err != nil {
		t.Fatal(err)
	}
	say(t, conn, `{"x":1,"y":1}`)
	if !closed(t, conn) || len(done()) != len(want) {
		t.Errorf("still moves once forgotten: %v", done())
	}
}

func TestAHeldButtonIsReleased(t *testing.T) {
	_, dial, done := mouseServer(t)
	// The phone leaves.
	conn, err := dial("", true)
	if err != nil {
		t.Fatal(err)
	}
	say(t, conn, `{"hold":true}`, `{"hold":true}`, `{"click":"left"}`)
	until(t, done, 1)
	_ = conn.CloseNow()
	if got := until(t, done, 2); !slices.Equal(got, []Mouse{down, up}) {
		t.Errorf("after leaving: %v", got)
	}
	// It says something that is not a gesture.
	conn, err = dial("", true)
	if err != nil {
		t.Fatal(err)
	}
	say(t, conn, `{"hold":true}`, `{"x":99999}`)
	if !closed(t, conn) || !slices.Equal(until(t, done, 4)[2:], []Mouse{down, up}) {
		t.Errorf("after nonsense: %v", done())
	}
}

func TestSilenceReleasesTheButton(t *testing.T) {
	holdSilence = 100 * time.Millisecond
	t.Cleanup(func() { holdSilence = 2 * time.Second })
	_, dial, done := mouseServer(t)
	conn, err := dial("", true)
	if err != nil {
		t.Fatal(err)
	}
	say(t, conn, `{"hold":true}`)
	if got := until(t, done, 2); !slices.Equal(got, []Mouse{down, up}) {
		t.Errorf("after a silence: %v", got)
	}
}
