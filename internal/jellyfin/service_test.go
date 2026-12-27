package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	old     = "66666666666666666666666666666666" // a film in no row
	seen    = "77777777777777777777777777777777" // a series in no row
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
	searched  url.Values
	episodes  url.Values // asked of a series
	watched   bool       // the series has no next episode
	empty     bool       // the series has no first episode either
	broken    bool       // NextUp fails
	advises   bool       // the server has suggestions
	films     bool       // and those made from the films watched
	advised   int        // how many times they were asked for
	asked     url.Values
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
	case path == "/Items/Suggestions" && f.advises:
		f.advised++
		f.asked = r.URL.Query()
		_, _ = w.WriteString(`{"Items":[{"Id":"` + old + `","Name":"Old film","Type":"Movie"},{"Id":"` + seen + `","Name":"Seen show","Type":"Series","UserData":{"Played":true}},{"Id":"` + series + `","Name":"Other show","Type":"Series"}]}`)
	case path == "/Movies/Recommendations" && f.films:
		_, _ = w.WriteString(`[{"Items":[{"Id":"` + idea(1) + `","Name":"A1"},{"Id":"` + idea(2) + `","Name":"A2"}]},{"Items":[{"Id":"` + idea(3) + `","Name":"B1"},{"Id":"` + episode + `","Name":"resumed"},{"Id":"` + old + `","Name":"Old film"}]}]`)
	case path == "/Items":
		f.searched = r.URL.Query()
		_, _ = w.WriteString(`{"Items":[{"Id":"` + old + `","Name":"Old film","Type":"Movie"},{"Id":"../evil","Name":"x"},{"Id":"` + seen + `","Name":"Seen show","Type":"Series"}]}`)
	case path == "/Shows/NextUp" && f.broken:
		w.WriteHeader(500)
	case path == "/Shows/NextUp" && f.watched:
		_, _ = w.WriteString(`{"Items":[]}`)
	case path == "/Shows/"+seen+"/Episodes":
		f.episodes = r.URL.Query()
		if f.empty {
			_, _ = w.WriteString(`{"Items":[]}`)
		} else {
			_, _ = w.WriteString(`{"Items":[{"Id":"` + strings.Repeat("8", 32) + `","UserData":{"PlaybackPositionTicks":99}}]}`)
		}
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

const here = `[{"Id":"here","Client":"Jellyfin Media Player","DeviceName":"salon","SupportsRemoteControl":true}]`

func TestSearch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeServer{sessions: here}
		s, _ := start(t, f, &memory{[]byte(`{"token":"token","userId":"` + userID + `","deviceId":"d"}`)})
		expect(t, s, source.StatusReady)
		if _, ok := s.Find(old); ok {
			t.Fatal("known before the search")
		}
		items, err := s.Search(t.Context(), "  old  ")
		if err != nil || len(items) != 2 || items[0].ID != old || items[1].ID != seen {
			t.Fatalf("items = %+v, %v", items, err)
		}
		for key, want := range map[string]string{
			"userId": userID, "searchTerm": "old", "recursive": "true", "includeItemTypes": "Movie,Series",
			"limit": "12", "enableTotalRecordCount": "false",
		} {
			if got := f.searched.Get(key); got != want {
				t.Errorf("%s = %q, want %q", key, got, want)
			}
		}
		item, ok := s.Find(old)
		if !ok {
			t.Fatal("the film found is unknown")
		}
		if err := s.Play(t.Context(), item); err != nil || !strings.Contains(f.played, "itemIds="+old) {
			t.Errorf("err = %v, played %q", err, f.played)
		}

		f.set(func() { f.searched = nil })
		for _, text := range []string{"", "   ", strings.Repeat("é", maxSearch+1)} {
			if _, err := s.Search(t.Context(), text); err == nil || f.searched != nil {
				t.Errorf("%q: err = %v, sent %v", text, err, f.searched)
			}
		}
		if _, err := s.Search(t.Context(), strings.Repeat("é", maxSearch)); err != nil {
			t.Error(err)
		}

		f.set(func() { f.down = true })
		if _, err := s.Search(t.Context(), "private"); err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("err = %v", err)
		}

		f.set(func() { f.down, f.searched = false, nil })
		s.SignOut()
		if _, err := s.Search(t.Context(), "old"); !errors.Is(err, source.ErrSignedOut) || f.searched != nil {
			t.Errorf("err = %v, sent %v", err, f.searched)
		}
	})
}

func TestSearchWithoutAccount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeServer{}
		s, _ := start(t, f, &memory{})
		expect(t, s, source.StatusSignedOut)
		if _, err := s.Search(t.Context(), "old"); !errors.Is(err, source.ErrSignedOut) || f.searched != nil {
			t.Errorf("err = %v, sent %v", err, f.searched)
		}
	})
	s := New("", "SALON", &memory{}, slog.New(slog.DiscardHandler), func() {})
	if _, err := s.Search(t.Context(), "old"); !errors.Is(err, source.ErrSignedOut) {
		t.Errorf("without a server: %v", err)
	}
}

func TestPlayWatchedSeries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeServer{sessions: here, watched: true}
		s, _ := start(t, f, &memory{[]byte(`{"token":"token","userId":"` + userID + `","deviceId":"d"}`)})
		expect(t, s, source.StatusReady)
		if _, err := s.Search(t.Context(), "seen"); err != nil {
			t.Fatal(err)
		}
		show, ok := s.Find(seen)
		if !ok {
			t.Fatal("the series found is unknown")
		}
		if err := s.Play(t.Context(), show); err != nil || !strings.Contains(f.played, "itemIds=8888") ||
			!strings.Contains(f.played, "startPositionTicks=0") {
			t.Errorf("err = %v, played %q", err, f.played)
		}
		if f.episodes.Get("userId") != userID || f.episodes.Get("season") != "1" || f.episodes.Get("limit") != "1" {
			t.Errorf("asked %v", f.episodes)
		}

		f.set(func() { f.empty, f.played = true, "" })
		if err := s.Play(t.Context(), show); err == nil || err.Error() != "no next episode" || f.played != "" {
			t.Errorf("err = %v, played %q", err, f.played)
		}

		f.set(func() { f.broken, f.episodes = true, nil })
		if err := s.Play(t.Context(), show); !hasStatus(err, http.StatusInternalServerError) || f.episodes != nil || f.played != "" {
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
