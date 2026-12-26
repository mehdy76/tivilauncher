package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tivilauncher/internal/source"
)

const retryInterval = 15 * time.Second // of internal/source

type memory struct {
	data []byte
	full bool
}

func (m *memory) Load() ([]byte, error) { return m.data, nil }
func (m *memory) Save(data []byte) error {
	if m.full {
		return errors.New("disk full")
	}
	m.data = data
	return nil
}
func (m *memory) Delete() error { m.data = nil; return nil }

// fakeTwitch answers like the real one, without a network so that synctest can
// control the time.
type fakeTwitch struct {
	mu       sync.Mutex
	approved bool
	down     bool
	refuse   bool
	blocked  int    // status given by something on the way, 0 for none
	forbid   bool   // the API refuses, the sign-in works
	access   string // the only valid access token
	refresh  string // the only valid refresh token
	issued   int
	revoked  string
	codes    int
	validate int

	// For the rest of the API: what each path answers, and what was asked.
	answers   map[string]func(*http.Request) reply
	asked     []*http.Request
	scopes    []string
	refreshes int
	slow      time.Duration // before any answer
	hang      string        // path that never answers
}

type reply struct {
	status int // 200 when 0
	body   string
	header http.Header
}

func (f *fakeTwitch) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	slow, hang := f.slow, f.hang
	f.mu.Unlock()
	if r.URL.Path == hang {
		<-r.Context().Done()
		return nil, r.Context().Err()
	}
	time.Sleep(slow)
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, fmt.Errorf("no network")
	}
	w := httptest.NewRecorder()
	if f.blocked != 0 {
		w.WriteHeader(f.blocked)
		_, _ = w.WriteString("<html>Please log in to this network</html>")
		return w.Result(), nil
	}
	fail := func(code int, message string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": code, "message": message})
	}
	issue := func() {
		f.issued++
		f.access, f.refresh = fmt.Sprint("access", f.issued), fmt.Sprint("refresh", f.issued)
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": f.access, "refresh_token": f.refresh})
	}
	_ = r.ParseForm()
	switch path := r.URL.Path; {
	case path == "/oauth2/device" && f.refuse:
		fail(400, "invalid client")
	case path == "/oauth2/device":
		f.codes++
		_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "d", "user_code": fmt.Sprint("CODE", f.codes),
			"verification_uri": "https://www.twitch.tv/activate", "expires_in": 60, "interval": 5})
	case path == "/oauth2/token" && r.Form.Get("grant_type") == "refresh_token":
		f.refreshes++
		if r.Form.Get("refresh_token") != f.refresh {
			fail(400, "Invalid refresh token")
			break
		}
		issue()
	case path == "/oauth2/token" && !f.approved:
		fail(400, "authorization_pending")
	case path == "/oauth2/token":
		issue()
	case path == "/oauth2/validate":
		f.validate++
		if r.Header.Get("Authorization") != "OAuth "+f.access {
			fail(401, "invalid access token")
			break
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"user_id": "42", "login": "me", "scopes": f.scopes})
	case path == "/oauth2/revoke":
		f.revoked = r.Form.Get("token")
	case path == "/helix/streams/followed" && f.forbid:
		fail(403, "Forbidden")
	case path == "/helix/streams/followed":
		if r.Header.Get("Authorization") != "Bearer "+f.access || r.Header.Get("Client-Id") != "id" || r.Form.Get("user_id") != "42" {
			fail(401, "Invalid OAuth token")
			break
		}
		_, _ = w.WriteString(`{"data":[
			{"user_id":"1","user_login":"kodi","user_name":"Kodi","title":" Hi ","game_name":"Chess","viewer_count":12,"thumbnail_url":"https://static-cdn.jtvnw.net/a-{width}x{height}.jpg"},
			{"user_id":"2","user_login":"--evil","user_name":"x"},
			{"user_id":"3","user_login":"other","user_name":"Other","thumbnail_url":"http://elsewhere/x.jpg"}]}`)
	case f.answers[path] != nil:
		f.asked = append(f.asked, r)
		if r.Header.Get("Authorization") != "Bearer "+f.access || r.Header.Get("Client-Id") != "id" {
			fail(401, "Invalid OAuth token")
			break
		}
		a := f.answers[path](r)
		for name, values := range a.header {
			w.Header()[name] = values
		}
		if a.status != 0 {
			w.WriteHeader(a.status)
		}
		_, _ = w.WriteString(a.body)
	default:
		fail(404, path)
	}
	return w.Result(), nil
}

func (f *fakeTwitch) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

// pass lets time pass. The lock tells the race detector that what the test did
// before comes first: sleeping does not.
func (f *fakeTwitch) pass(d time.Duration) {
	f.set(func() {})
	time.Sleep(d)
	synctest.Wait()
}

// start runs a service in a synctest bubble.
func start(t *testing.T, f *fakeTwitch, store source.Store) (*Service, *bytes.Buffer) {
	var logs bytes.Buffer
	p := &provider{client: newClient("id")}
	p.client.http = &http.Client{Transport: f}
	s := newService(p, store, slog.New(slog.NewTextHandler(&logs, nil)), func() {})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	synctest.Wait()
	return s, &logs
}

func expect(t *testing.T, s *Service, want source.Status) source.State[[]Stream] {
	t.Helper()
	synctest.Wait()
	state := s.State()
	if state.Status != want {
		t.Fatalf("status = %s, want %s", state.Status, want)
	}
	return state
}

func TestSignIn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, store := &fakeTwitch{}, &memory{}
		s, logs := start(t, f, store)
		expect(t, s, source.StatusSignedOut)

		s.Enter()
		if code := expect(t, s, source.StatusCode).Code; code != "CODE1" {
			t.Errorf("code = %s", code)
		}
		f.pass(70 * time.Second)
		if code := expect(t, s, source.StatusCode).Code; code != "CODE2" {
			t.Errorf("after expiry, code = %s", code)
		}
		s.Leave()
		expect(t, s, source.StatusSignedOut)

		s.Enter()
		expect(t, s, source.StatusCode)
		f.set(func() { f.approved = true })
		f.pass(6 * time.Second)
		streams := expect(t, s, source.StatusReady).Items
		if len(streams) != 2 || streams[0].Login != "kodi" || streams[0].Title != "Hi" || streams[1].Thumbnail != "" {
			t.Errorf("streams = %+v", streams)
		}
		if !strings.HasPrefix(streams[0].Thumbnail, "https://static-cdn.jtvnw.net/a-640x360.jpg?t=") {
			t.Errorf("thumbnail = %s", streams[0].Thumbnail)
		}
		if !bytes.Contains(store.data, []byte("refresh1")) {
			t.Error("the session was not saved")
		}
		if text := logs.String(); strings.Contains(text, "access1") || strings.Contains(text, "refresh1") || strings.Contains(text, "CODE") {
			t.Errorf("a secret was logged: %s", text)
		}
	})
}

func TestSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeTwitch{access: "new", refresh: "good"}
		store := &memory{data: []byte(`{"access_token":"old","refresh_token":"good"}`)}
		s, _ := start(t, f, store)
		expect(t, s, source.StatusReady) // the expired token was refreshed
		if !bytes.Contains(store.data, []byte("refresh1")) {
			t.Error("a refresh token works once: the new one must be saved")
		}

		f.set(func() { f.down = true })
		f.pass(refreshInterval)
		if state := expect(t, s, source.StatusOffline); len(state.Items) != 2 {
			t.Error("the last known channels disappeared")
		}
		f.set(func() { f.down = false })
		f.pass(retryInterval)
		expect(t, s, source.StatusReady)

		before := f.validate
		f.pass(3 * time.Hour)
		if n := f.validate - before; n < 2 || n > 4 {
			t.Errorf("validated %d times in 3 hours", n)
		}

		f.set(func() { f.access, f.refresh = "x", "x" }) // revoked by the user
		f.pass(refreshInterval)
		expect(t, s, source.StatusSignedOut)
		if store.data != nil {
			t.Error("the dead session was kept")
		}
	})
}

func TestRefusedAndUnconfigured(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, _ := start(t, &fakeTwitch{refuse: true}, &memory{})
		s.Enter()
		expect(t, s, source.StatusRefused)
		s.Leave()
		expect(t, s, source.StatusSignedOut)
	})
	s := New("", &memory{}, slog.New(slog.DiscardHandler), func() {})
	s.Run(t.Context())
	if s.State().Status != source.StatusUnconfigured {
		t.Error("works without a client identifier")
	}
}

func TestSessionSurvivesTemporaryRefusals(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeTwitch{access: "new", refresh: "good"}
		store := &memory{data: []byte(`{"access_token":"old","refresh_token":"good"}`), full: true}
		s, _ := start(t, f, store)
		expect(t, s, source.StatusReady)
		store.full = false
		f.pass(refreshInterval)
		expect(t, s, source.StatusReady)
		if !bytes.Contains(store.data, []byte("refresh1")) {
			t.Error("a failed save was not tried again")
		}
		for _, status := range []int{400, 401, 403} {
			f.set(func() { f.blocked = status })
			f.pass(refreshInterval)
			expect(t, s, source.StatusOffline)
			f.set(func() { f.blocked = 0 })
			f.pass(retryInterval)
			expect(t, s, source.StatusReady)
		}
		f.set(func() { f.forbid = true; f.access = "expired by Twitch" })
		f.pass(refreshInterval)
		expect(t, s, source.StatusOffline)
		f.set(func() { f.forbid = false })
		f.pass(retryInterval)
		expect(t, s, source.StatusReady)
	})
}

func TestSignOut(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeTwitch{access: "a", refresh: "r"}
		store := &memory{data: []byte(`{"access_token":"a","refresh_token":"r"}`)}
		s, _ := start(t, f, store)
		expect(t, s, source.StatusReady)
		s.SignOut()
		if state := s.State(); state.Status != source.StatusSignedOut || state.Items != nil {
			t.Errorf("state = %+v", state)
		}
		expect(t, s, source.StatusSignedOut)
		if f.revoked != "a" || store.data != nil {
			t.Errorf("revoked %q, stored %q", f.revoked, store.data)
		}
		s.Enter()
		expect(t, s, source.StatusCode) // another account can sign in
	})
}
