package seerr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tivilauncher/internal/module"
)

const (
	home    = "http://192.168.1.10:5055"
	goodOne = "MTIzNDU2Nzg5MGFiY2RlZg=="
)

type memory struct{ data []byte }

func (m *memory) Load() ([]byte, error)  { return m.data, nil }
func (m *memory) Save(data []byte) error { m.data = data; return nil }
func (m *memory) Delete() error          { m.data = nil; return nil }

// fakeServer is as strict as Seerr about what it is asked.
type fakeServer struct {
	mu       sync.Mutex
	at       string // where it answers
	redirect string
	page     bool // a router answers there
	down     bool
	keys     []string
	asked    []string
	posted   string
	answer   int         // to a request
	message  string      // with it
	state    int         // of request 7, waiting by default
	hold     func()      // called before the key is checked
	series   func() bool // whether the popular ones can be read
}

func (f *fakeServer) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	reply := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	if key := r.Header.Get("X-Api-Key"); key != "" {
		f.keys = append(f.keys, r.URL.Host+" "+key)
	}
	host := r.URL.Scheme + "://" + r.URL.Host
	if f.redirect != "" && host != f.redirect {
		response, _ := reply(http.StatusMovedPermanently, "")
		response.Header.Set("Location", f.redirect+r.URL.Path)
		return response, nil
	}
	if f.down || host != f.at {
		return nil, errors.New("no route to host")
	}
	if f.page {
		return reply(200, "<html>")
	}
	// The spaces must be %20, and nothing may be left as it is.
	if strings.ContainsAny(r.URL.RawQuery, "+:/?#[]@!$'()*,;") {
		return reply(400, `{"message":"must be url encoded"}`)
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	if path == "/auth/me" && f.hold != nil {
		f.hold()
	}
	if path == "/status" {
		return reply(200, `{"version":"3.5.2"}`)
	}
	if r.Header.Get("X-Api-Key") != goodOne {
		return reply(403, `{"status":403,"error":"You do not have permission to access this endpoint"}`)
	}
	f.asked = append(f.asked, r.Method+" "+path+"?"+r.URL.RawQuery)
	switch {
	case path == "/discover/tv" && f.series != nil && !f.series():
		return reply(500, `{"message":"Unable to retrieve series."}`)
	case path == "/auth/me":
		return reply(200, `{"id":1,"displayName":"Admin"}`)
	case path == "/discover/movies" && r.URL.Query().Has("language"):
		return reply(200, `{"page":1,"totalPages":1,"results":[]}`)
	case strings.HasPrefix(path, "/discover/"), path == "/search":
		return reply(200, `{"page":1,"totalPages":3,"totalResults":5,"results":[
			{"id":1,"mediaType":"movie","title":"Dune","releaseDate":"2021-09-15","posterPath":"/dune.jpg","mediaInfo":{"mediaType":"movie","status":5}},
			{"id":2,"mediaType":"tv","name":"Dark","firstAirDate":null,"posterPath":null,"mediaInfo":{"mediaType":"movie","status":5}},
			{"id":3,"mediaType":"person","name":"Somebody"},
			{"id":4,"mediaType":"collection","title":"Dune Collection"},
			{"id":5,"mediaType":"movie","title":"Odd","releaseDate":"","posterPath":"/../x?y"}]}`)
	case path == "/movie/1":
		return reply(200, `{"id":1,"title":"Dune","status":"Released","runtime":155,"voteAverage":7.8,"releaseDate":"2021-09-15","backdropPath":"/b.jpg","genres":[{"id":1,"name":"Science-Fiction"}],
			"voteCount":12000,"tagline":" Au-dela ","credits":{"cast":[{"name":"T. C.","character":"Paul","profilePath":"/t.jpg"},{"name":"Z.","character":""}],"crew":[{"name":"H. Z.","job":"Music"},{"name":"D. V.","job":"Director"}]},
			"releases":{"results":[{"iso_3166_1":"US","release_dates":[{"type":3,"release_date":"2021-10-22T00:00:00.000Z"},{"type":4,"release_date":"2021-12-03T00:00:00.000Z"}]},{"iso_3166_1":"FR","release_dates":[{"type":1,"release_date":"2021-09-06T00:00:00.000Z"},{"type":3,"release_date":"2021-09-16T00:00:00.000Z"},{"type":4,"release_date":"2022-01-17T00:00:00.000Z"}]}]},
			"mediaInfo":{"mediaType":"movie","status":3,"downloadStatus":[{"size":1000,"sizeLeft":250,"status":"downloading"}],
			"requests":[{"id":7,"status":2,"createdAt":"2026-12-01T10:00:00.000Z","seasons":[],"requestedBy":{"displayName":"Ana"}},{"id":6,"status":3},{"id":8,"status":1}]}}`)
	case path == "/movie/1/ratingscombined":
		return reply(200, `{"rt":{"criticsScore":83,"criticsRating":"Certified Fresh","audienceScore":90},"imdb":{"criticsScore":8.1}}`)
	case path == "/tv/2/ratings":
		return reply(200, `{"title":"Dark","criticsScore":95,"criticsRating":"Fresh"}`)
	case strings.HasSuffix(path, "/ratings"):
		return reply(404, `{"message":"Ratings not found."}`)
	case path == "/tv/2":
		return reply(200, `{"id":2,"name":"Dark","firstAirDate":"2017-12-01","episodeRunTime":[],"status":"Ended","runtime":null,"createdBy":[{"name":"J. F."}],"nextEpisodeToAir":null,
			"seasons":[{"seasonNumber":0,"name":"Specials","episodeCount":3},{"seasonNumber":1,"name":"Season 1","episodeCount":10},{"seasonNumber":2,"episodeCount":8},{"seasonNumber":3,"episodeCount":8},{"seasonNumber":4,"episodeCount":0},{"seasonNumber":5,"episodeCount":1}],
			"mediaInfo":{"mediaType":"tv","status":4,"status4k":3,"seasons":[{"seasonNumber":1,"status":5,"status4k":3},{"seasonNumber":2,"status":1},{"seasonNumber":5,"status":7}],
			"requests":[{"id":9,"status":1,"seasons":[{"seasonNumber":2}]},{"id":10,"status":2,"is4k":true,"seasons":[{"seasonNumber":3}]}]}}`)
	case path == "/service/radarr", path == "/service/sonarr":
		return reply(200, `[{"id":0,"isDefault":true,"is4k":false,"activeProfileId":4},{"id":1,"isDefault":false,"is4k":false},{"id":2,"isDefault":true,"is4k":true,"activeProfileId":5}]`)
	case path == "/service/radarr/0":
		return reply(200, `{"server":{},"profiles":[{"id":1,"name":"Any"},{"id":4,"name":"HD-1080p"}]}`)
	case path == "/service/radarr/2":
		return reply(200, `{"server":{},"profiles":[{"id":5,"name":"Ultra-HD"}]}`)
	case path == "/request" && r.Method == http.MethodGet:
		return reply(200, `{"pageInfo":{"pages":2,"page":1},"results":[
			{"id":7,"type":"movie","status":2,"media":{"tmdbId":1,"status":3,"downloadStatus":[{"size":1000,"sizeLeft":250}]},"requestedBy":{"displayName":"Ana"}},
			{"id":9,"type":"tv","status":2,"media":{"tmdbId":2,"status":4,"downloadStatus":[{"size":10,"sizeLeft":0,"episode":{"seasonNumber":1}},{"size":10,"sizeLeft":5,"episode":{"seasonNumber":2}}]},"seasons":[{"seasonNumber":2}]},
			{"id":5,"type":"movie","status":2,"media":{"tmdbId":1,"status":5}},
			{"id":4,"type":"movie","status":1,"media":{"tmdbId":404,"status":2}}]}`)
	case path == "/request":
		data, _ := io.ReadAll(r.Body)
		f.posted = string(data)
		return reply(f.answer, `{"message":"`+f.message+`"}`)
	case path == "/request/7" && r.Method == http.MethodGet:
		return reply(200, `{"id":7,"status":`+strconv.Itoa(max(1, f.state))+`}`)
	case r.Method == http.MethodDelete:
		return reply(f.answer, "")
	}
	return reply(500, `{"message":"Unable to retrieve movie."}`)
}

type bench struct {
	*Service
	server *fakeServer
	secret *memory
	saved  *Settings
	log    *bytes.Buffer
}

func newBench(t *testing.T, url string, kept *session) *bench {
	t.Helper()
	b := &bench{server: &fakeServer{at: home}, secret: &memory{}, saved: &Settings{URL: url}, log: &bytes.Buffer{}}
	if kept != nil {
		b.secret.data, _ = json.Marshal(kept)
	}
	b.Service = newService(module.Host{
		Log: slog.New(slog.NewTextHandler(b.log, nil)), Changed: func() {}, Language: func() string { return "fr" },
		Settings: func() module.Settings { return b.saved }, Save: func(s module.Settings) { b.saved = s.(*Settings) }, Secret: b.secret,
	}, b.server)
	return b
}

func ready(t *testing.T) *bench { return newBench(t, home, &session{goodOne, home}) }

func call[T any](t *testing.T, b *bench, method, argument string) T {
	t.Helper()
	answer, err := b.Call(t.Context(), method, json.RawMessage(argument))
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return answer.(T)
}

func (b *bench) state() State { return b.State().(State) }

func TestAddresses(t *testing.T) {
	for typed, want := range map[string]string{
		"192.168.1.10":                   "http://192.168.1.10:5055 http://192.168.1.10",
		"nas:8080/":                      "http://nas:8080",
		" seerr.example.com ":            "https://seerr.example.com",
		"https://example.com/seerr/?a#b": "https://example.com/seerr",
		"http://192.168.1.10":            "http://192.168.1.10",
		"http://seerr.example.com":       "",
		"ftp://nas":                      "",
		"http://me:secret@nas":           "",
		"":                               "",
	} {
		if got := strings.Join(addresses(typed), " "); got != want {
			t.Errorf("%q: got %q, want %q", typed, got, want)
		}
	}
	if (&Settings{URL: "http://seerr.example.com"}).Validate() == nil || (&Settings{URL: home}).Validate() != nil || (&Settings{}).Validate() != nil {
		t.Error("wrong settings")
	}
}

func TestConnect(t *testing.T) {
	b := newBench(t, "", nil)
	if s := b.state(); s.Address != "" || s.Status != "unconfigured" {
		t.Errorf("at first: %+v", s)
	}
	connect := func(address, key string) string {
		return call[string](t, b, "connect", `{"address":"`+address+`","key":"`+key+`"}`)
	}
	for _, test := range []struct{ address, key, want string }{
		{"http://example.com", goodOne, "address"},
		{"192.168.1.99", goodOne, "offline"},
		{"192.168.1.10", "", "key"},
		{"192.168.1.10", "bad", "key"},
		{"192.168.1.10", "b\\nd", "key"},
	} {
		if got := connect(test.address, test.key); got != test.want {
			t.Errorf("%+v: got %q", test, got)
		}
	}
	if b.secret.data != nil || b.saved.URL != "" {
		t.Error("a refused server was kept")
	}
	if got := connect("192.168.1.10", " "+goodOne+" "); got != "" || b.saved.URL != home || b.state().Address != home || b.state().Status != "ready" {
		t.Errorf("got %q, %+v", got, b.state())
	}
	if got := connect(home+"/", ""); got != "" {
		t.Errorf("the kept key: got %q", got)
	}
	// The kept key is that of one server only.
	b.server.at, b.server.keys = "http://192.168.1.66:5055", nil
	if got := connect("192.168.1.66", ""); got != "key" || len(b.server.keys) != 0 {
		t.Errorf("another server: got %q, sent %q", got, b.server.keys)
	}
	b.server.page = true
	if got := connect("192.168.1.66", goodOne); got != "notseerr" || len(b.server.keys) != 0 {
		t.Errorf("a router: got %q, sent %q", got, b.server.keys)
	}
}

func TestForget(t *testing.T) {
	b := ready(t)
	if _, err := b.Call(t.Context(), "forget", json.RawMessage("null")); err != nil || b.secret.data != nil || b.saved.URL != "" || b.state().Status != "unconfigured" {
		t.Errorf("%v, %+v", err, b.state())
	}
	if _, err := b.Call(t.Context(), "browse", json.RawMessage(`{"list":"movies"}`)); err == nil {
		t.Error("browsing nothing")
	}
}

func TestRedirect(t *testing.T) {
	b := newBench(t, "", nil)
	b.server.at, b.server.redirect = "https://nas.local", "https://nas.local"
	if got := call[string](t, b, "connect", `{"address":"http://nas.local","key":"`+goodOne+`"}`); got != "" || b.saved.URL != "https://nas.local" {
		t.Errorf("to https: %q, %q", got, b.saved.URL)
	}
	// Elsewhere, or later: the key does not follow.
	b.server.at, b.server.redirect, b.server.keys = "https://evil.example", "https://evil.example", nil
	if got := call[string](t, b, "connect", `{"address":"http://nas.local","key":"`+goodOne+`"}`); got != "notseerr" {
		t.Errorf("elsewhere: %q", got)
	}
	if _, err := b.Call(t.Context(), "browse", json.RawMessage(`{"list":"movies","page":1}`)); err == nil {
		t.Error("a redirection was followed")
	}
	for _, sent := range b.server.keys {
		if strings.HasPrefix(sent, "evil") {
			t.Errorf("the key was sent to %q", sent)
		}
	}
}

func TestLists(t *testing.T) {
	b := ready(t)
	page := call[Page](t, b, "search", `{"text":"l'été & moi: 100% #1 c++","page":2}`)
	want := []Title{
		{Movie, 1, "Dune", 2021, "https://image.tmdb.org/t/p/w342/dune.jpg", Available},
		{Series, 2, "Dark", 0, "", None}, // what it knows is about a film
		{Movie, 5, "Odd", 0, "", None},
	}
	if !slices.Equal(page.Items, want) || page.Pages != 3 {
		t.Errorf("got %+v", page)
	}
	if got := b.server.asked[0]; got != "GET /search?language=fr&page=2&query=l%27%C3%A9t%C3%A9%20%26%20moi%3A%20100%25%20%231%20c%2B%2B" {
		t.Errorf("asked %s", got)
	}
	for _, list := range []string{"trending", "movies", "series", "upcoming"} {
		if page := call[Page](t, b, "browse", `{"list":"`+list+`","page":1}`); len(page.Items) == 0 {
			t.Errorf("%s is empty", list)
		}
	}
	if _, err := b.Call(t.Context(), "browse", json.RawMessage(`{"list":"../settings"}`)); err == nil {
		t.Error("an unknown list")
	}
}

func TestTitle(t *testing.T) {
	b := ready(t)
	film := call[Detail](t, b, "title", `{"kind":"movie","id":1}`)
	if film.Minutes != 155 || film.Genres[0] != "Science-Fiction" || film.Availability != Processing || film.Backdrop != "https://image.tmdb.org/t/p/w1280/b.jpg" {
		t.Errorf("film %+v", film)
	}
	if r := film.Requests; len(r) != 2 || r[0].ID != 8 || !r[0].Cancellable || r[1].Progress != 0.75 || r[1].Cancellable || r[1].By != "Ana" {
		t.Errorf("requests %+v", r)
	}
	series := call[Detail](t, b, "title", `{"kind":"tv","id":2}`)
	want := []Season{{1, "Season 1", 10, Available, Processing}, {2, "", 8, Pending, None}, {3, "", 8, None, Processing}, {5, "", 1, None, None}}
	if !slices.Equal(series.Seasons, want) {
		t.Errorf("seasons %+v", series.Seasons)
	}
	if a := film.About; a.Released != "2021-09-16" || a.Digital != "2022-01-17" || a.Votes != 12000 || a.Tagline != "Au-dela" || !slices.Equal(a.By, []string{"D. V."}) ||
		!slices.Equal(a.Cast, []Person{{"T. C.", "Paul", "https://image.tmdb.org/t/p/w185/t.jpg"}, {"Z.", "", ""}}) {
		t.Errorf("about the film %+v", a)
	}
	if a := series.About; a.Released != "2017-12-01" || a.State != "ended" || a.Next != "" || !slices.Equal(a.By, []string{"J. F."}) {
		t.Errorf("about the series %+v", a)
	}
	// The page counts on lists, never on null.
	data, _ := json.Marshal(film)
	if strings.Contains(string(data), "null") {
		t.Errorf("%s", data)
	}
	if _, err := b.Call(t.Context(), "title", json.RawMessage(`{"kind":"../user","id":1}`)); err == nil {
		t.Error("an unknown kind")
	}
}

func TestRatings(t *testing.T) {
	b := ready(t)
	for argument, want := range map[string]Ratings{
		`{"kind":"movie","id":1}`: {83, 90, 8.1},
		`{"kind":"tv","id":2}`:    {95, 0, 0},
		`{"kind":"tv","id":3}`:    {}, // nobody rated it
	} {
		if got := call[Ratings](t, b, "ratings", argument); got != want {
			t.Errorf("%s: %+v", argument, got)
		}
	}
	if _, err := b.Call(t.Context(), "ratings", json.RawMessage(`{"kind":"../user","id":1}`)); err == nil {
		t.Error("an unknown kind")
	}
}

func TestRequests(t *testing.T) {
	b := ready(t)
	page := call[RequestPage](t, b, "requests", `{"page":1}`)
	if len(page.Items) != 4 || page.Pages != 2 {
		t.Fatalf("got %+v", page)
	}
	i := page.Items
	if i[0].Title.Title != "Dune" || i[0].Title.Availability != Processing || i[0].Progress != 0.75 || i[0].State != "approved" {
		t.Errorf("a film: %+v", i[0])
	}
	if i[1].Title.Title != "Dark" || i[1].Progress != 0.5 { // of its own season
		t.Errorf("a season: %+v", i[1])
	}
	if i[2].State != "completed" || i[3].Title.Title != "" || !i[3].Cancellable {
		t.Errorf("the others: %+v %+v", i[2], i[3])
	}
	if b.state().Status != "ready" {
		t.Error("one unknown title is not a server that fails")
	}
	b.server.asked = nil
	call[RequestPage](t, b, "requests", `{"page":2}`)
	if n := len(b.server.asked); n != 2 || !strings.Contains(strings.Join(b.server.asked, " "), "skip=20") { // the list, and the unknown one
		t.Errorf("asked again: %q", b.server.asked)
	}
}

func TestRequest(t *testing.T) {
	b := ready(t)
	for _, test := range []struct {
		status        int
		message, want string
	}{
		{201, "", ""},
		{202, "No seasons available to request", "nothing"},
		{403, "Series Quota exceeded.", "quota"},
		{403, "This media is blocklisted.", "blocked"},
		{403, "You do not have permission to make series requests.", "denied"},
		{409, "Request for this media already exists.", "duplicate"},
	} {
		b.server.answer, b.server.message = test.status, test.message
		if got := call[string](t, b, "request", `{"kind":"tv","id":2,"seasons":[1,3]}`); got != test.want {
			t.Errorf("%d %s: got %q", test.status, test.message, got)
		}
	}
	if b.server.posted != `{"mediaId":2,"mediaType":"tv","seasons":[1,3]}` {
		t.Errorf("sent %s", b.server.posted)
	}
	call[string](t, b, "request", `{"kind":"movie","id":1,"seasons":[]}`)
	if b.server.posted != `{"mediaId":1,"mediaType":"movie"}` {
		t.Errorf("sent %s", b.server.posted)
	}
	b.server.answer = 500
	if _, err := b.Call(t.Context(), "request", json.RawMessage(`{"kind":"movie","id":1}`)); err == nil {
		t.Error("a failure was not told")
	}
	for status, want := range map[int]bool{204: true, 404: true, 401: false} {
		b.server.answer = status
		if got := call[bool](t, b, "cancel", `{"id":7}`); got != want {
			t.Errorf("cancel, %d: got %v", status, got)
		}
	}
}

func TestCancelWhatWasApproved(t *testing.T) {
	b := ready(t)
	b.server.answer, b.server.state = 204, statusApproved
	if call[bool](t, b, "cancel", `{"id":7}`) || strings.Contains(strings.Join(b.server.asked, " "), "DELETE") {
		t.Errorf("asked %q", b.server.asked)
	}
}

// The user gave up a slow server, and chose something else before it answered.
func TestConnectOvertaken(t *testing.T) {
	b := newBench(t, "", nil)
	b.server.hold = func() {
		if err := b.forget(); err != nil {
			t.Error(err)
		}
	}
	argument := json.RawMessage(`{"address":"` + home + `","key":"` + goodOne + `"}`)
	if _, err := b.Call(t.Context(), "connect", argument); err == nil || b.secret.data != nil || b.saved.URL != "" || b.state().Status != "unconfigured" {
		t.Errorf("%v, %+v", err, b.state())
	}
}

func TestQualities(t *testing.T) {
	b := ready(t)
	want := []Quality{{0, 1, "Any", false, false}, {0, 4, "HD-1080p", false, true}, {2, 5, "Ultra-HD", true, true}}
	if got := call[[]Quality](t, b, "qualities", `{"kind":"movie"}`); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
	// Sonarr is down behind Seerr.
	if _, err := b.Call(t.Context(), "qualities", json.RawMessage(`{"kind":"tv"}`)); err == nil || b.state().Status == "offline" {
		t.Errorf("%v, %+v", err, b.state())
	}
	b.server.answer = 201
	call[string](t, b, "request", `{"kind":"movie","id":1,"seasons":[],"quality":{"server":0,"profile":1,"fourK":false}}`)
	if b.server.posted != `{"is4k":false,"mediaId":1,"mediaType":"movie","profileId":1,"serverId":0}` {
		t.Errorf("sent %s", b.server.posted)
	}
	call[string](t, b, "request", `{"kind":"movie","id":1,"seasons":[],"quality":null}`)
	if b.server.posted != `{"mediaId":1,"mediaType":"movie"}` {
		t.Errorf("by default, sent %s", b.server.posted)
	}
}

func TestStatus(t *testing.T) {
	if s := newBench(t, home, nil).state(); s.Status != "refused" {
		t.Errorf("without a key: %+v", s)
	}
	if s := newBench(t, home, &session{goodOne, "http://nas"}).state(); s.Status != "refused" {
		t.Errorf("the key of another server: %+v", s)
	}
	b := ready(t)
	browse := func() { _, _ = b.Call(t.Context(), "browse", json.RawMessage(`{"list":"movies"}`)) }
	b.server.down = true
	if browse(); b.state().Status != "offline" {
		t.Errorf("down: %+v", b.state())
	}
	b.server.down = false
	if browse(); b.state().Status != "ready" {
		t.Errorf("back: %+v", b.state())
	}
	b = newBench(t, home, &session{"changed", home})
	if browse(); b.state().Status != "refused" {
		t.Errorf("another key: %+v", b.state())
	}
	if strings.Contains(b.log.String(), "changed") {
		t.Errorf("the key is in the log: %s", b.log)
	}
}

func TestRunWaitsForTheServer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := ready(t)
		b.server.down = true
		ctx, cancel := context.WithCancel(t.Context())
		go b.Run(ctx)
		synctest.Wait()
		if s := b.state().Status; s != "offline" {
			t.Errorf("status %q", s)
		}
		b.server.mu.Lock()
		b.server.down = false
		b.server.mu.Unlock()
		time.Sleep(firstRetry)
		synctest.Wait()
		if s := b.state().Status; s != "ready" {
			t.Errorf("once it is back: %q", s)
		}
		cancel()
	})
}
