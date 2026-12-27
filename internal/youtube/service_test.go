package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tivilauncher/internal/source"
)

type memory struct {
	mu   sync.Mutex
	data []byte
}

func (m *memory) Load() ([]byte, error)  { m.mu.Lock(); defer m.mu.Unlock(); return m.data, nil }
func (m *memory) Save(data []byte) error { m.mu.Lock(); defer m.mu.Unlock(); m.data = data; return nil }
func (m *memory) Delete() error          { return m.Save(nil) }

var credentials = Credentials{ClientID: "1-a.apps.googleusercontent.com", ClientSecret: "fake-secret"}

// fakeGoogle answers like the real one, without a network so that synctest can
// control the time.
type fakeGoogle struct {
	mu       sync.Mutex
	secret   string // the right one
	approved bool
	access   string // the only valid access token
	failure  string // reason given by the API, none when empty
	channels int
	names    []string // of the first channels, the others being N0, N1...
	asked    map[string]int
	revoked  string
	searched url.Values // the last search
	charts   []string   // popular lists asked for: region and category
	noCharts bool
}

func (g *fakeGoogle) RoundTrip(r *http.Request) (*http.Response, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	status, body := g.answer(r)
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func (g *fakeGoogle) answer(r *http.Request) (int, string) {
	path := strings.TrimPrefix(r.URL.Path, "/youtube/v3")
	g.asked[path]++
	switch path {
	case "/device/code":
		return 200, `{"device_code":"d","user_code":"ABC-DEF","verification_url":"https://www.google.com/device","expires_in":1800,"interval":5}`
	case "/revoke":
		g.revoked = r.FormValue("token")
		return 200, `{}`
	case "/token":
		switch {
		case r.FormValue("client_secret") != g.secret:
			return 401, `{"error":"invalid_client"}`
		case r.FormValue("grant_type") == "refresh_token" && r.FormValue("refresh_token") != "refresh":
			return 400, `{"error":"invalid_grant"}`
		case r.FormValue("grant_type") == "refresh_token":
			g.access = "renewed"
			return 200, `{"access_token":"renewed"}`
		case !g.approved:
			return 428, `{"error":"authorization_pending"}`
		}
		g.access = "first"
		return 200, `{"access_token":"first","refresh_token":"refresh"}`
	}
	if r.Header.Get("Authorization") != "Bearer "+g.access {
		return 401, `{"error":{"errors":[{"reason":"authError"}]}}`
	}
	if g.failure != "" {
		return 403, fmt.Sprintf(`{"error":{"errors":[{"reason":%q}]}}`, g.failure)
	}
	return g.data(path, r)
}

func (g *fakeGoogle) data(path string, r *http.Request) (int, string) {
	query := r.URL.Query()
	list := func(items []string, next string) (int, string) {
		return 200, fmt.Sprintf(`{"items":[%s],"nextPageToken":%q}`, strings.Join(items, ","), next)
	}
	var items []string
	switch path {
	case "/subscriptions":
		first, next := 0, ""
		if query.Get("pageToken") != "" {
			first = 50
		} else if g.channels > 50 {
			next = "2"
		}
		for i := first; i < min(first+50, g.channels); i++ {
			name := fmt.Sprint("N", i)
			if i < len(g.names) {
				name = g.names[i]
			}
			items = append(items, fmt.Sprintf(`{"snippet":{"title":%q,"thumbnails":{"default":{"url":"https://yt3.ggpht.com/a"}},"resourceId":{"channelId":"c%d"}}}`, name, i))
		}
		return list(items, next)
	case "/channels":
		for _, id := range strings.Split(query.Get("id"), ",") {
			items = append(items, fmt.Sprintf(`{"contentDetails":{"relatedPlaylists":{"uploads":"u%s"}}}`, id))
		}
	case "/playlistItems":
		if query.Get("playlistId") != "uc0" {
			return 404, `{"error":{"errors":[{"reason":"playlistNotFound"}]}}`
		}
		for i, id := range []string{"yesterday--", "short------", "--today----", "upcoming---", "live-------"} {
			items = append(items, fmt.Sprintf(`{"contentDetails":{"videoId":%q,"videoPublishedAt":"1999-12-0%dT00:00:00Z"}}`, id, i+1))
		}
		items = append(items, `{"contentDetails":{"videoId":"private----"}}`, `{"contentDetails":{"videoId":"--bad&id=1","videoPublishedAt":"1999-12-01T00:00:00Z"}}`)
	case "/search":
		g.searched = r.URL.Query()
		for _, id := range []string{"yesterday--", "short------", "--bad&id=1", "tiny-------", "live-------", "upcoming---", "--today----"} {
			items = append(items, fmt.Sprintf(`{"id":{"kind":"youtube#video","videoId":%q}}`, id))
		}
	case "/videos":
		if query.Get("chart") != "" {
			g.charts = append(g.charts, query.Get("regionCode")+query.Get("videoCategoryId"))
			if g.noCharts || query.Get("videoCategoryId") == "10" {
				return 404, `{"error":{"errors":[{"reason":"videoChartNotFound"}]}}`
			}
			for _, v := range [][3]string{{"popular-1--", "20", "PT10M"}, {"popular-2--", "24", "PT10M"}, {"popularshort", "20", "PT50S"}, {"--today----", "20", "PT10M"}} {
				items = append(items, fmt.Sprintf(`{"id":%q,"snippet":{"title":"P","channelTitle":"P","channelId":"p","categoryId":%q,"publishedAt":"1999-12-31T00:00:00Z","liveBroadcastContent":"none"},"contentDetails":{"duration":%q}}`, v[0], v[1], v[2]))
			}
			return list(items, "")
		}
		video := func(id, published, live, duration string) string {
			title := "T"
			if id == "yesterday--" {
				title = "L'Été à Zürich"
			}
			return fmt.Sprintf(`{"id":%q,"snippet":{"title":%q,"channelTitle":"C","channelId":"c0","categoryId":"10","publishedAt":%q,"liveBroadcastContent":%q,
				"thumbnails":{"high":{"url":"https://i.ytimg.com/h.jpg"},"default":{"url":"https://i.ytimg.com/d.jpg"}}},
				"contentDetails":{"duration":%q}}`, id, title, published, live, duration)
		}
		// synctest starts at midnight UTC 2000-01-01.
		return list([]string{
			video("yesterday--", "1999-12-30T00:00:00Z", "none", "PT1H2M3S"),
			video("short------", "1999-12-31T22:00:00Z", "none", "PT2M59S"),
			video("tiny-------", "1999-12-31T23:00:00Z", "none", "PT1M"),
			video("--today----", "1999-12-31T20:00:00Z", "none", "PT10M"),
			video("upcoming---", "1999-12-31T21:00:00Z", "upcoming", "P0D"),
			video("live-------", "1999-12-20T21:00:00Z", "live", "P0D"),
		}, "")
	}
	return list(items, "")
}

func (g *fakeGoogle) count(path string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.asked[path]
}

// popular is the lists of popular videos asked for.
func (g *fakeGoogle) popular() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.charts)
}

func (g *fakeGoogle) change(f func()) { g.mu.Lock(); defer g.mu.Unlock(); f() }

func run(t *testing.T, g *fakeGoogle, store *memory, test func(s *Service)) {
	synctest.Test(t, func(t *testing.T) {
		g.secret, g.asked = credentials.ClientSecret, map[string]int{}
		p := &provider{client: newClient(credentials), log: slog.New(slog.DiscardHandler)}
		p.client.http.Transport = g
		s := newService(p, store, slog.New(slog.DiscardHandler), func() {})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { s.Run(ctx); close(done) }()
		synctest.Wait()
		test(s)
		cancel()
		<-done
	})
}

func kept(access string) *memory {
	data, _ := json.Marshal(session{ClientID: credentials.ClientID, Access: access, Refresh: "refresh"})
	return &memory{data: data}
}

func ids(videos []Video) (list []string) {
	for _, v := range videos {
		list = append(list, v.ID)
	}
	return list
}

func TestSignInThenShow(t *testing.T) {
	g, store := &fakeGoogle{channels: 60}, &memory{}
	run(t, g, store, func(s *Service) {
		if s.State().Status != source.StatusSignedOut {
			t.Fatalf("status %s", s.State().Status)
		}
		s.Enter()
		synctest.Wait()
		if got := s.State(); got.Status != source.StatusCode || got.Code != "ABC-DEF" || got.URL != "https://www.google.com/device" {
			t.Fatalf("state %+v", got)
		}
		g.change(func() { g.approved = true })
		time.Sleep(6 * time.Second)
		synctest.Wait()
		got := s.State()
		if got.Status != source.StatusReady || fmt.Sprint(ids(got.Items.Recent)) != "[--today---- live-------]" || fmt.Sprint(ids(got.Items.Earlier)) != "[yesterday--]" {
			t.Fatalf("state %+v", got)
		}
		if v := got.Items.Earlier[0]; v.Seconds != 3723 || v.Channel != "C" || v.Image != "https://i.ytimg.com/h.jpg" || v.Live {
			t.Errorf("video %+v", v)
		}
		if v, ok := s.Find("--today----"); !ok || v.Address() != "https://www.youtube.com/watch?v=--today----" {
			t.Errorf("found %+v, %v", v, ok)
		}
		if _, ok := s.Find("other"); ok {
			t.Error("found an unknown video")
		}
		if g.count("/subscriptions") != 2 || g.count("/channels") != 2 || g.count("/playlistItems") != 60 {
			t.Errorf("asked %v", g.asked)
		}
		s.SignOut()
		synctest.Wait()
		if data, _ := store.Load(); data != nil || g.revoked != "refresh" || len(s.State().Items.Recent) != 0 {
			t.Errorf("after signing out: %q, revoked %q", data, g.revoked)
		}
	})
}

func TestChannel(t *testing.T) {
	g := &fakeGoogle{channels: 2, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		if got := s.State().Items.Channels; len(got) != 2 || got[1] != (Channel{ID: "c1", Name: "N1", Image: "https://yt3.ggpht.com/a"}) {
			t.Fatalf("channels %+v", got)
		}
		g.change(func() { g.access = "other" }) // the session has to be renewed
		before := g.count("/videos")
		for range 3 {
			videos, err := s.Channel(context.Background(), "c0")
			if err != nil || fmt.Sprint(ids(videos)) != "[--today---- yesterday-- live-------]" {
				t.Fatalf("videos %v, %v", ids(videos), err)
			}
		}
		if n := g.count("/videos") - before; n != 1 {
			t.Errorf("asked %d times", n)
		}
		if videos, err := s.Channel(context.Background(), "c1"); err != nil || len(videos) != 0 {
			t.Errorf("a channel without videos: %v, %v", videos, err)
		}
		if _, err := s.Channel(context.Background(), "stranger"); err == nil {
			t.Error("gave a channel that is not followed")
		}
		time.Sleep(channelTime)
		g.change(func() { g.failure = "quotaExceeded" })
		if _, err := s.Channel(context.Background(), "c0"); !errors.Is(err, errQuota) {
			t.Errorf("error %v", err)
		}
		s.SignOut()
		if _, err := s.Channel(context.Background(), "c0"); err == nil {
			t.Error("gave a channel without an account")
		}
	})
}

func TestSearch(t *testing.T) {
	g := &fakeGoogle{channels: 1, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		if _, ok := s.Find("short------"); ok {
			t.Fatal("a Short is in the rows")
		}
		g.change(func() { g.failure = "quotaExceeded" })
		if _, err := s.Search(context.Background(), "été"); !errors.Is(err, errQuota) {
			t.Errorf("error %v", err)
		}
		g.change(func() { g.failure = "" })
		search := func(text string, asked int) {
			t.Helper()
			videos, err := s.Search(context.Background(), text)
			if err != nil || fmt.Sprint(ids(videos)) != "[yesterday-- short------ live------- --today----]" {
				t.Fatalf("videos %v, %v", ids(videos), err)
			}
			if n := g.count("/search"); n != asked {
				t.Errorf("%q: %d searches, not %d", text, n, asked)
			}
		}
		search(" Été à Zürich ", 2) // the failure is not remembered
		if q := g.searched; q.Get("q") != "Été à Zürich" || q.Get("type") != "video" || q.Get("part") != "snippet" || q.Get("maxResults") != "25" {
			t.Errorf("asked %v", q)
		}
		search("ete a ZURICH !", 2)
		search("another", 3)
		if v, ok := s.Find("short------"); !ok || v.Seconds != 179 {
			t.Errorf("found %+v, %v", v, ok)
		}
		time.Sleep(searchTime)
		if _, ok := s.Find("short------"); !ok {
			t.Error("forgot what may still be on screen")
		}
		search("été à zürich", 4)
		for i := range 2 * maxSearchesAt {
			search(fmt.Sprint("text ", i), 5+i)
		}
		if len(s.searches) > maxSearchesAt {
			t.Errorf("keeps %d searches", len(s.searches))
		}

		before := g.count("/search")
		for _, text := range []string{"", " \t", strings.Repeat("é", maxSearch+1)} {
			if _, err := s.Search(context.Background(), text); err == nil {
				t.Errorf("searched for %q", text)
			}
		}
		s.SignOut()
		if _, err := s.Search(context.Background(), "text 63"); !errors.Is(err, source.ErrSignedOut) {
			t.Errorf("without an account: %v", err)
		}
		if n := g.count("/search"); n != before {
			t.Errorf("%d useless searches", n-before)
		}
	})
}

func TestFollowed(t *testing.T) {
	g := &fakeGoogle{channels: 2, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		followed := func(text, want string) {
			t.Helper()
			if videos, err := s.Followed(context.Background(), text); err != nil || fmt.Sprint(ids(videos)) != want {
				t.Errorf("%q gave %v, %v", text, ids(videos), err)
			}
		}
		followed("zurich ETE", "[yesterday--]")
		followed("zurich c", "[yesterday--]") // the name of the channel counts
		followed("zuri", "[]")
		followed("zurich nothing", "[]")
		followed("?!", "[]")
		if n := g.count("/channels"); n != 1 {
			t.Errorf("asked for a channel %d times", n-1)
		}
		followed("n 0", "[--today---- yesterday-- live-------]") // named N0
		followed("t", "[--today---- live-------]")               // now known twice
		s.mu.Lock()
		s.channels["c1"] = remembered{videos: []Video{{ID: "old--------", Title: "Old one"}}}
		s.channels["stranger"] = remembered{videos: []Video{{ID: "stranger---", Title: "Old one"}}}
		s.mu.Unlock()
		followed("old", "[old--------]")
		if _, err := s.Followed(context.Background(), " "); err == nil {
			t.Error("accepted an empty text")
		}
		s.SignOut()
		if _, err := s.Followed(context.Background(), "zurich"); !errors.Is(err, source.ErrSignedOut) {
			t.Errorf("without an account: %v", err)
		}
		if n := g.count("/search"); n != 0 {
			t.Errorf("spent %d searches", n)
		}
	})
}

func TestFollowedBySound(t *testing.T) {
	// Only c0 has videos, so what is given tells which channel was chosen.
	for text, names := range map[string][]string{
		"skizi":    {"Squeezie"},
		"Squeezie": {"Squeezie", "Skizi"}, // the exact name, though both sound alike
		"Skizi":    {"Skizi", "Squeezie"},
		"zera tor": {"ZeratoR"},
	} {
		g := &fakeGoogle{channels: len(names), names: names, access: "first"}
		run(t, g, kept("first"), func(s *Service) {
			if videos, err := s.Followed(context.Background(), text); err != nil || len(videos) != 3 {
				t.Errorf("%q gave %v, %v", text, ids(videos), err)
			}
			if n := g.count("/search"); n != 0 {
				t.Errorf("spent %d searches", n)
			}
		})
	}
	// An exact name wins over one that only sounds alike and comes before.
	g := &fakeGoogle{channels: 2, names: []string{"Squeezie", "Skizi"}, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		if videos, err := s.Followed(context.Background(), "skizi"); err != nil || len(videos) != 0 {
			t.Errorf("gave %v, %v", ids(videos), err)
		}
	})
	// Too short a sound tells nothing.
	g = &fakeGoogle{channels: 1, names: []string{"Sia"}, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		if videos, err := s.Followed(context.Background(), "cya"); err != nil || len(videos) != 0 {
			t.Errorf("gave %v, %v", ids(videos), err)
		}
	})
}

func TestNamed(t *testing.T) {
	names := []string{"Squeezie", "Mister V", "Joueur du Grenier", "ZeratoR", "Cyprien", "Sia"}
	g := &fakeGoogle{channels: 60, names: names, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		asked := g.count("/subscriptions") + g.count("/channels")
		for text, want := range map[string]string{
			"mets la dernière vidéo de skizi":      "[Squeezie]",
			"lance mister vi":                      "[Mister V]",
			"le joueur du grenier":                 "[Joueur du Grenier]",
			"une vidéo de zera tor":                "[ZeratoR]",
			"skizi ou siprien ou Sia":              "[Sia Squeezie Cyprien]", // exact first
			"skizi, zerator, siprien et mister vi": "[ZeratoR Squeezie Mister V]",
			"la chaîne N 12":                       "[N12]",
			"cya":                                  "[]",
			"quelle heure est-il":                  "[]",
			"":                                     "[]",
		} {
			got := s.Named(text)
			if fmt.Sprint(got) != want || (want == "[]" && got != nil) {
				t.Errorf("%q gave %q", text, got)
			}
		}
		if n := g.count("/subscriptions") + g.count("/channels") - asked; n != 0 || g.count("/search") != 0 {
			t.Errorf("asked %v", g.asked)
		}
	})
}

func TestSearchUnconfigured(t *testing.T) {
	s := New(Credentials{}, &memory{}, slog.New(slog.DiscardHandler), func() {})
	if _, err := s.Search(t.Context(), "text"); !errors.Is(err, source.ErrSignedOut) {
		t.Errorf("search: %v", err)
	}
	if _, err := s.Followed(t.Context(), "text"); !errors.Is(err, source.ErrSignedOut) {
		t.Errorf("followed: %v", err)
	}
}

func TestQuota(t *testing.T) {
	g := &fakeGoogle{channels: 100, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		for range 50 { // the user comes and goes
			s.Enter()
			s.Leave()
			synctest.Wait()
		}
		if n := g.count("/subscriptions"); n != 2 {
			t.Errorf("asked %d times at once", n)
		}
		time.Sleep(24 * time.Hour)
		total := 0
		g.change(func() {
			for _, n := range g.asked {
				total += n
			}
		})
		if total < 2000 || total > dailyBudget+200 {
			t.Errorf("%d units in a day", total)
		}
	})
}

func TestQuotaUsedUp(t *testing.T) {
	g := &fakeGoogle{channels: 1, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		g.change(func() { g.failure = "quotaExceeded" })
		time.Sleep(16 * time.Minute)
		before := g.count("/subscriptions")
		if got := s.State(); got.Status != source.StatusOffline || len(got.Items.Recent) == 0 {
			t.Fatalf("lost the videos: %+v", got)
		}
		time.Sleep(30 * time.Minute)
		if n := g.count("/subscriptions"); n != before {
			t.Errorf("insisted %d times", n-before)
		}
		g.change(func() { g.failure = "" })
		time.Sleep(time.Hour)
		if s.State().Status != source.StatusReady {
			t.Errorf("status %s", s.State().Status)
		}
	})
}

func TestRenew(t *testing.T) {
	g, store := &fakeGoogle{channels: 1, access: "other"}, kept("expired")
	run(t, g, store, func(s *Service) {
		if s.State().Status != source.StatusReady {
			t.Fatalf("status %s", s.State().Status)
		}
		var kept session
		if data, _ := store.Load(); json.Unmarshal(data, &kept) != nil || kept.Access != "renewed" || kept.Refresh != "refresh" {
			t.Errorf("kept %q %q", kept.Access, kept.Refresh)
		}
	})
}

func TestSessionOver(t *testing.T) {
	for name, s := range map[string]session{
		"revoked":            {ClientID: credentials.ClientID, Access: "expired", Refresh: "revoked"},
		"another identifier": {ClientID: "other", Access: "first", Refresh: "refresh"},
	} {
		t.Run(name, func(t *testing.T) {
			data, _ := json.Marshal(s)
			run(t, &fakeGoogle{channels: 1, access: "first"}, &memory{data: data}, func(s *Service) {
				if s.State().Status != source.StatusSignedOut {
					t.Errorf("status %s", s.State().Status)
				}
			})
		})
	}
}

func TestWrongSettings(t *testing.T) {
	g := &fakeGoogle{}
	run(t, g, &memory{}, func(s *Service) {
		g.change(func() { g.secret = "another" })
		s.Enter()
		synctest.Wait()
		if s.State().Status != source.StatusRefused {
			t.Errorf("a wrong secret gave %s", s.State().Status)
		}
	})
	g = &fakeGoogle{channels: 1, access: "first", failure: "accessNotConfigured"}
	run(t, g, kept("first"), func(s *Service) {
		if s.State().Status != source.StatusRefused {
			t.Errorf("a disabled API gave %s", s.State().Status)
		}
		g.change(func() { g.failure = "" })
		time.Sleep(time.Minute)
		s.Enter()
		synctest.Wait()
		if s.State().Status != source.StatusReady {
			t.Errorf("once enabled: %s", s.State().Status)
		}
	})
}

func TestDuration(t *testing.T) {
	for text, want := range map[string]time.Duration{
		"PT15M51S": 15*time.Minute + 51*time.Second, "PT2H": 2 * time.Hour, "P1DT1S": 24*time.Hour + time.Second,
		"P0D": 0, "": 0, "x": 0,
	} {
		if got := duration(text); got != want {
			t.Errorf("%q gave %s", text, got)
		}
	}
}

func TestCredentials(t *testing.T) {
	store := &memory{}
	if c, err := LoadCredentials(store); err != nil || c.Valid() {
		t.Errorf("without any: %v", err)
	}
	if err := credentials.Save(store); err != nil {
		t.Fatal(err)
	}
	if c, err := LoadCredentials(store); err != nil || c != credentials {
		t.Errorf("not kept, %v", err)
	}
	_ = store.Save([]byte(`{}`))
	if _, err := LoadCredentials(store); err == nil {
		t.Error("accepted nothing")
	}
	s := New(Credentials{}, store, slog.New(slog.DiscardHandler), func() {})
	if s.State().Status != source.StatusUnconfigured || !errors.Is(s.Do(t.Context(), nil), source.ErrSignedOut) {
		t.Errorf("status %s", s.State().Status)
	}
}

func TestBuiltIn(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	client := func(c Credentials) *client { return New(c, &memory{}, log, func() {}).client }
	if client(Credentials{}) != nil {
		t.Error("configured without credentials")
	}
	BuiltInClientID, BuiltInClientSecret = "2-"+credentials.ClientID, credentials.ClientSecret
	defer func() { BuiltInClientID, BuiltInClientSecret = "", "" }()
	if c := client(Credentials{}); c == nil || c.credentials != BuiltIn() {
		t.Error("does not use those built in")
	}
	if c := client(credentials); c == nil || c.credentials != credentials {
		t.Error("those of the user do not come first")
	}
}
