package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

type memory struct{ data []byte }

func (m *memory) Load() ([]byte, error)  { return m.data, nil }
func (m *memory) Save(data []byte) error { m.data = data; return nil }
func (m *memory) Delete() error          { m.data = nil; return nil }

const (
	film    = "11111111111111111111111111111111"
	episode = "22222222222222222222222222222222"
	series  = "33333333333333333333333333333333"
	userID  = "44444444444444444444444444444444"
)

type fakeServer struct {
	mu        sync.Mutex
	disabled  bool
	confirmed bool
	revoked   bool
	proxy     bool // something on the way answers 401 to everything
	down      bool
	sessions  string
	played    string
	header    string
}

func (f *fakeServer) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return nil, errors.New("no network")
	}
	w := httptest.NewRecorder()
	f.header = r.Header.Get("Authorization")
	signedIn := strings.Contains(f.header, `Token="token"`) && !f.revoked
	switch path := r.URL.Path; {
	case f.proxy, path == "/QuickConnect/Initiate" && f.disabled:
		w.WriteHeader(401)
	case path == "/QuickConnect/Initiate":
		_, _ = w.WriteString(`{"Secret":"s3cret","Code":"123456"}`)
	case path == "/QuickConnect/Connect":
		_ = json.NewEncoder(w).Encode(map[string]any{"Authenticated": f.confirmed})
	case path == "/Users/AuthenticateWithQuickConnect":
		_, _ = w.WriteString(`{"AccessToken":"token","User":{"Id":"` + userID + `"}}`)
	case path == "/System/Info/Public":
		_, _ = w.WriteString(`{"Id":"x","Version":"10.11.0"}`)
	case !signedIn:
		w.WriteHeader(401)
	case path == "/UserItems/Resume":
		_, _ = w.WriteString(`{"Items":[{"Id":"` + episode + `","Name":"Pilot","Type":"Episode","SeriesName":"Show","IndexNumber":1,"ParentIndexNumber":2,
			"RunTimeTicks":36000000000,"ImageTags":{"Primary":"t"},"UserData":{"PlaybackPositionTicks":18000000000,"PlayedPercentage":50}},
			{"Id":"../evil","Name":"x"}]}`)
	case path == "/Items/Latest":
		_, _ = w.WriteString(`[{"Id":"` + film + `","Name":"Film","Type":"Movie","ProductionYear":1999,"ImageTags":{"Primary":"p"},"BackdropImageTags":["b"]},{"Id":"` + series + `","Name":"Other show","Type":"Series"}]`)
	case path == "/Shows/NextUp":
		_, _ = w.WriteString(`{"Items":[{"Id":"` + strings.Repeat("5", 32) + `","UserData":{"PlaybackPositionTicks":77}}]}`)
	case path == "/Sessions":
		_, _ = w.WriteString(f.sessions)
	case strings.HasSuffix(path, "/Playing"):
		f.played = r.Method + " " + r.URL.RequestURI()
		w.WriteHeader(204)
	case path == "/Sessions/Logout":
		f.revoked = true
		w.WriteHeader(204)
	default:
		w.WriteHeader(404)
	}
	return w.Result(), nil
}

func (f *fakeServer) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

// pass lets time pass. The lock tells the race detector that what the test did
// before comes first: sleeping does not.
func (f *fakeServer) pass(d time.Duration) {
	f.set(func() {})
	time.Sleep(d)
	synctest.Wait()
}

func start(t *testing.T, f *fakeServer, store source.Store) (*Service, *bytes.Buffer) {
	var logs bytes.Buffer
	s := New("https://tv.example/", "SALON", store, slog.New(slog.NewTextHandler(&logs, nil)), func() {})
	s.provider.client.http.Transport = f
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return s, &logs
}

func expect(t *testing.T, s *Service, want source.Status) source.State[Items] {
	t.Helper()
	synctest.Wait()
	state := s.State()
	if state.Status != want {
		t.Fatalf("status = %s, want %s", state.Status, want)
	}
	return state
}

func TestSignInAndRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, store := &fakeServer{disabled: true}, &memory{}
		s, logs := start(t, f, store)
		s.Enter()
		expect(t, s, source.StatusRefused)
		f.set(func() { f.disabled = false })
		f.pass(15 * time.Second)
		if state := expect(t, s, source.StatusCode); state.Code != "123456" || state.URL != "https://tv.example/web/#/quickconnect" {
			t.Errorf("state = %+v", state)
		}
		f.set(func() { f.down = true })
		f.pass(codeInterval)
		f.set(func() { f.down, f.confirmed = false, true })
		f.pass(codeInterval)
		items := expect(t, s, source.StatusReady).Items
		if len(items.Resume) != 1 || len(items.Latest) != 2 {
			t.Fatalf("items = %+v", items)
		}
		e, m := items.Resume[0], items.Latest[0]
		if e.Title != "Show" || e.Subtitle != "Pilot" || e.Season != 2 || e.Episode != 1 || e.Minutes != 30 || e.Progress != 0.5 {
			t.Errorf("episode = %+v", e)
		}
		if !strings.HasPrefix(e.Image, "https://tv.example/Items/"+episode+"/Images/Primary?") ||
			!strings.Contains(m.Image, "/Images/Backdrop?") || strings.Contains(m.Image, "token") {
			t.Errorf("images = %s, %s", e.Image, m.Image)
		}
		if text := logs.String(); strings.Contains(text, "s3cret") || strings.Contains(text, "token") {
			t.Errorf("a secret was logged: %s", text)
		}

		s.Leave()
		s.SignOut()
		expect(t, s, source.StatusSignedOut)
		if !f.revoked || store.data != nil {
			t.Error("still signed in")
		}
	})
}

func TestSessionEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeServer{}
		s, _ := start(t, f, &memory{[]byte(`{"token":"token","userId":"` + userID + `","deviceId":"d"}`)})
		expect(t, s, source.StatusReady)
		f.set(func() { f.proxy = true })
		f.pass(refreshInterval)
		if state := expect(t, s, source.StatusOffline); len(state.Items.Resume) != 1 {
			t.Error("the last known items disappeared")
		}
		f.set(func() { f.proxy, f.revoked = false, true })
		f.pass(15 * time.Second)
		expect(t, s, source.StatusSignedOut)
	})
}

func TestPlay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeServer{sessions: `[
			{"Id":"bedroom","Client":"Jellyfin Media Player","DeviceName":"BEDROOM","SupportsRemoteControl":true},
			{"Id":"web","Client":"Jellyfin Web","DeviceName":"salon","SupportsRemoteControl":true},
			{"Id":"old","Client":"Jellyfin Media Player","DeviceName":"salon","SupportsRemoteControl":false}]`}
		s, _ := start(t, f, &memory{[]byte(`{"token":"token","userId":"` + userID + `","deviceId":"d"}`)})
		expect(t, s, source.StatusReady)
		item, ok := s.Find(episode)
		if _, unknown := s.Find("unknown"); !ok || unknown {
			t.Fatal("wrong items")
		}
		time.AfterFunc(3*time.Second, func() {
			f.set(func() {
				f.sessions = `[{"Id":"here","Client":"Jellyfin Media Player","DeviceName":"salon","SupportsRemoteControl":true}]`
			})
		})
		if err := s.Play(t.Context(), item); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(f.played, "POST /Sessions/here/Playing?") || !strings.Contains(f.played, "itemIds="+episode) ||
			!strings.Contains(f.played, "startPositionTicks=18000000000") {
			t.Errorf("played %q", f.played)
		}
		show, _ := s.Find(series)
		if err := s.Play(t.Context(), show); err != nil || !strings.Contains(f.played, "itemIds=5555") || !strings.Contains(f.played, "startPositionTicks=77") {
			t.Errorf("series: %v, played %q", err, f.played)
		}
		f.set(func() { f.sessions, f.played = `[]`, "" })
		if err := s.Play(t.Context(), item); !errors.Is(err, errNoPlayer) || f.played != "" {
			t.Errorf("err = %v, played %q", err, f.played)
		}
	})
}

func TestSessionOfAnotherServer(t *testing.T) {
	contacted := false
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { contacted = true }))
	defer server.Close()
	p := &provider{client: newClient(server.URL, "")}
	stored := []byte(`{"token":"token","userId":"u","deviceId":"d","server":"https://other.example"}`)
	if _, err := p.Fetch(t.Context(), stored, nil); !errors.Is(err, source.ErrSessionOver) || contacted {
		t.Errorf("err = %v, token sent to the wrong server: %v", err, contacted)
	}
	if err := p.Revoke(t.Context(), stored); err != nil || contacted {
		t.Errorf("err = %v, token sent to the wrong server: %v", err, contacted)
	}
}
