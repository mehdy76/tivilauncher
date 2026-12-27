package qbittorrent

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
	"sync/atomic"
	"testing"
	"time"

	"tivilauncher/internal/module"
)

const (
	id1 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	id2 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

	answer = `[{"hash":"` + id2 + `","name":"Old film","state":"stalledUP","progress":1,"size":5e9,"completed":5000000000,
"dlspeed":0,"upspeed":1000,"eta":3600,"num_seeds":0,"num_leechs":2,"ratio":-1,"category":"radarr","added_on":1700000000,
"completion_on":1700003600,"save_path":"/data/films"},
{"hash":"` + id1 + `","name":"Show S01","state":"downloading","progress":0.5,"size":2000,"completed":1000,
"dlspeed":3000000,"upspeed":10,"eta":720,"num_seeds":4,"num_leechs":1,"ratio":0.1,"category":"tv-sonarr","added_on":1690000000,
"completion_on":4294967295,"save_path":"/data/tv"}]`
)

// fakeServer is a qBittorrent. Version 4 and 5 do not answer the same.
type fakeServer struct {
	*httptest.Server
	five bool

	mu       sync.Mutex
	open     bool // lets everybody in
	password string
	session  string
	body     string
	tries    int // logins with a wrong password
	logins   int // all of them
	asked    []string
	banned   bool
	broken   bool
}

func newFake(t *testing.T, five bool) *fakeServer {
	t.Helper()
	f := &fakeServer{five: five, password: "secret-pw", body: answer}
	f.Server = httptest.NewServer(f)
	t.Cleanup(f.Close)
	return f
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	if r.Header.Get("Origin") != "" || r.Header.Get("Referer") != "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	name := "SID"
	if f.five {
		name = "QBT_SID_8080"
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v2/")
	if path == "auth/login" {
		f.logins++
		switch right := r.PostFormValue("username") == "admin" && r.PostFormValue("password") == f.password; {
		case r.Method != http.MethodPost:
			w.WriteHeader(http.StatusMethodNotAllowed)
		case f.banned:
			w.WriteHeader(http.StatusForbidden)
		case right:
			f.session = fmt.Sprint("s", f.logins)
			w.Header().Set("Set-Cookie", name+"="+f.session+"; HttpOnly; path=/")
			if f.five {
				w.WriteHeader(http.StatusNoContent)
			} else {
				_, _ = w.Write([]byte("Ok."))
			}
		default:
			if f.tries++; f.tries >= 5 {
				f.banned = true
			}
			if f.five {
				w.WriteHeader(http.StatusUnauthorized)
			} else {
				_, _ = w.Write([]byte("Fails."))
			}
		}
		return
	}
	if c, err := r.Cookie(name); !f.open && (err != nil || f.session == "" || c.Value != f.session) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	stop, start := "torrents/pause", "torrents/resume"
	if f.five {
		stop, start = "torrents/stop", "torrents/start"
	}
	switch path {
	case "torrents/info":
		_, _ = w.Write([]byte(f.body))
	case stop, start:
		f.asked = append(f.asked, path+" "+r.PostFormValue("hashes"))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakeServer) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (f *fakeServer) count(n *int) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *n
}

// memory is a secret that is not encrypted.
type memory struct {
	mu   sync.Mutex
	data []byte
	fail bool
}

func (m *memory) Load() ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.data, nil
}

func (m *memory) Save(data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("disk full")
	}
	m.data = data
	return nil
}

func (m *memory) Delete() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = nil
	return nil
}

func (m *memory) keep(t *testing.T, a account) {
	t.Helper()
	if err := (kept{account: a}).save(m); err != nil {
		t.Fatal(err)
	}
}

func (m *memory) stopped() string {
	k, _ := load(m)
	return k.Stopped
}

type running struct {
	*Service
	secret  *memory
	changes atomic.Int64
	shown   atomic.Bool
	stop    func()
}

func start(t *testing.T, secret *memory, address string, log *slog.Logger) *running {
	t.Helper()
	r := &running{secret: secret}
	r.shown.Store(true)
	r.Service = New(log, secret, func() {
		_ = r.State() // as the launcher does: no lock may be held
		r.changes.Add(1)
	}, r.shown.Load)
	r.fast, r.slow = 5*time.Millisecond, 20*time.Millisecond
	r.SetURL(address)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(done)
	}()
	r.stop = func() { cancel(); <-done }
	t.Cleanup(r.stop)
	return r
}

func (r *running) until(t *testing.T, what string, ok func(State) bool) State {
	t.Helper()
	for range 1000 {
		if s := r.State(); ok(s) {
			return s
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("never %s: %+v", what, r.State())
	return State{}
}

func (r *running) untilStatus(t *testing.T, status string) State {
	t.Helper()
	return r.until(t, status, func(s State) bool { return s.Status == status })
}

var quiet = slog.New(slog.DiscardHandler)

func text(s string) *string { return &s }

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.10:8080":               "http://192.168.1.10:8080",
		" localhost:8080 ":                "http://localhost:8080",
		"nas:8080":                        "http://nas:8080",
		"nas.lan:8080":                    "http://nas.lan:8080",
		"[::1]:8080":                      "http://[::1]:8080",
		"qb.example.com":                  "https://qb.example.com",
		"https://qb.example.com/path/":    "https://qb.example.com/path",
		"http://10.0.0.2:8080/#/x":        "http://10.0.0.2:8080",
		"http://10.0.0.2:8080/?a=b":       "http://10.0.0.2:8080",
		"":                                "",
		"http://qb.example.com":           "",
		"http://8.8.8.8":                  "",
		"http://[2001:4860:4860::8888]":   "",
		"ftp://nas":                       "",
		"http://admin:pw@nas:8080":        "",
		"admin:pw@nas:8080":               "",
		"nas:port":                        "",
		"two words":                       "",
		"https://":                        "",
		"http://192.168.1.10.example.com": "",
	} {
		got, err := Address(in)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q gave %q, %v", in, got, err)
		}
		if err != nil && strings.Contains(err.Error(), "pw") {
			t.Errorf("%q: the error tells the password", in)
		}
		if want != "" {
			if again, err := Address(got); again != got || err != nil {
				t.Errorf("%q became %q, %v", got, again, err)
			}
		}
	}
}

func TestBothVersions(t *testing.T) {
	for _, five := range []bool{false, true} {
		f := newFake(t, five)
		secret := &memory{}
		secret.keep(t, account{f.URL, "admin", "secret-pw"})
		r := start(t, secret, f.URL, quiet)
		s := r.untilStatus(t, Ready)
		if s.Down != 3000000 || s.Up != 1010 || s.Total != 2 || s.User != "admin" || s.Updated == nil {
			t.Errorf("five %v: %+v", five, s)
		}
		first, last := s.Torrents[0], s.Torrents[1]
		if first.ID != id1 || first.State != Downloading || *first.ETA != 720 || first.Finished != nil || *first.Added != "2023-07-22T04:26:40Z" || first.Seeds != 4 || first.Peers != 1 {
			t.Errorf("first %+v", first)
		}
		if last.State != Seeding || last.ETA != nil || last.Ratio != 0 || last.Size != 5e9 || last.Folder != "/data/films" || *last.Finished != "2023-11-14T23:13:20Z" {
			t.Errorf("last %+v", last)
		}
		if err := errors.Join(r.Pause(t.Context(), id1, true), r.Pause(t.Context(), id1, false)); err != nil {
			t.Error(err)
		}
		if r.Pause(t.Context(), "all", true) == nil || r.Pause(t.Context(), id1+"|"+id2, true) == nil {
			t.Error("several torrents at once")
		}
		want := "torrents/pause " + id1 + ",torrents/resume " + id1
		if five {
			want = "torrents/stop " + id1 + ",torrents/start " + id1
		}
		f.set(func() {
			if got := strings.Join(f.asked, ","); got != want {
				t.Errorf("asked %s", got)
			}
			f.session = "" // it expires
		})
		r.until(t, "logged in again", func(State) bool { return f.count(&f.logins) == 2 })
		if f.count(&f.tries) != 0 {
			t.Error("a wrong password was sent")
		}
	}
}

func TestNothingNewIsNotTold(t *testing.T) {
	f := newFake(t, true)
	f.open = true
	r := start(t, &memory{}, f.URL, quiet)
	r.untilStatus(t, Ready)
	time.Sleep(20 * time.Millisecond)
	before := r.changes.Load()
	time.Sleep(60 * time.Millisecond)
	if n := r.changes.Load(); n != before {
		t.Errorf("told %d times", n-before)
	}
	f.set(func() { f.body = `[]` })
	if s := r.until(t, "empty", func(s State) bool { return s.Total == 0 }); s.Torrents == nil {
		t.Error("null for the page")
	}
	if f.count(&f.logins) != 0 {
		t.Error("logged in for nothing")
	}
}

// The most important one: a wrong password is sent once, even after a restart.
func TestNeverBanned(t *testing.T) {
	for _, five := range []bool{false, true} {
		f := newFake(t, five)
		secret := &memory{}
		secret.keep(t, account{f.URL, "admin", "wrong"})
		for range 3 {
			r := start(t, secret, f.URL, quiet)
			r.untilStatus(t, Refused)
			for range 10 {
				r.Refresh()
				time.Sleep(2 * time.Millisecond)
			}
			r.until(t, "written", func(State) bool { return secret.stopped() == Refused })
			r.stop()
		}
		if n := f.count(&f.logins); n != 1 {
			t.Errorf("five %v: %d logins", five, n)
		}
		// The settings window of the PC writes another one, or the same again.
		r := start(t, secret, f.URL, quiet)
		r.untilStatus(t, Refused)
		secret.keep(t, account{f.URL, "admin", "wrong"})
		r.until(t, "tried again", func(State) bool { return f.count(&f.logins) == 2 && secret.stopped() == Refused })
		secret.keep(t, account{f.URL, "admin", "secret-pw"})
		r.untilStatus(t, Ready)
		if n := f.count(&f.tries); n != 2 {
			t.Errorf("%d failures", n)
		}
	}
}

func TestNotMarkedStillStops(t *testing.T) {
	f := newFake(t, true)
	secret := &memory{}
	secret.keep(t, account{f.URL, "admin", "wrong"})
	secret.fail = true
	r := start(t, secret, f.URL, quiet)
	r.untilStatus(t, Refused)
	time.Sleep(50 * time.Millisecond)
	if n := f.count(&f.logins); n != 1 {
		t.Errorf("%d logins", n)
	}
}

func TestBanned(t *testing.T) {
	f := newFake(t, true)
	f.banned = true
	secret := &memory{}
	secret.keep(t, account{f.URL, "admin", "secret-pw"})
	r := start(t, secret, f.URL, quiet)
	r.untilStatus(t, Banned)
	time.Sleep(30 * time.Millisecond)
	if n := f.count(&f.logins); n != 1 {
		t.Errorf("%d logins", n)
	}
	if secret.stopped() != "" {
		t.Error("a ban was kept, though it ends by itself")
	}
	f.set(func() { f.banned = false })
	r.mu.Lock()
	c := r.client
	r.mu.Unlock()
	c.mu.Lock()
	c.tried = c.tried.Add(-banRetry)
	c.mu.Unlock()
	r.Refresh()
	r.untilStatus(t, Ready)
}

func TestOffline(t *testing.T) {
	f := newFake(t, true)
	f.open = true
	r := start(t, &memory{}, f.URL, quiet)
	r.untilStatus(t, Ready)
	f.set(func() { f.broken = true })
	if s := r.untilStatus(t, Offline); len(s.Torrents) != 2 || s.Updated == nil {
		t.Errorf("forgot %+v", s)
	}
	f.set(func() { f.broken = false })
	r.untilStatus(t, Ready)
}

// The password goes to the address it was entered for, and to no other.
func TestPasswordOfAnotherAddress(t *testing.T) {
	f := newFake(t, true)
	secret := &memory{}
	secret.keep(t, account{"http://nas:8080", "admin", "secret-pw"})
	if s := start(t, secret, f.URL, quiet).untilStatus(t, Refused); s.User != "" {
		t.Errorf("%+v", s)
	}
	if f.count(&f.logins) != 0 {
		t.Error("the password was sent")
	}
	// Nor when only the address is changed, on the TV or on the PC.
	reason := Connect(t.Context(), secret, Login{URL: f.URL, User: "admin"}, func(string) error { t.Error("saved"); return nil })
	if reason != Refused || f.count(&f.logins) != 0 {
		t.Errorf("%q after %d logins", reason, f.count(&f.logins))
	}
}

func TestLateAnswer(t *testing.T) {
	asked, release := make(chan struct{}, 1), make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked <- struct{}{}
		<-release
		_, _ = w.Write([]byte(answer))
	}))
	defer slow.Close()
	defer close(release)
	r := start(t, &memory{}, slow.URL, quiet)
	<-asked
	r.SetURL("")
	time.Sleep(20 * time.Millisecond)
	if s := r.State(); s.Status != "" || s.URL != "" || s.Total != 0 {
		t.Errorf("%+v", s)
	}
}

func TestPace(t *testing.T) {
	var asked atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()
	r := &running{}
	r.Service = New(quiet, &memory{}, func() {}, r.shown.Load)
	var home atomic.Bool
	r.atHome = home.Load
	r.fast, r.slow = 5*time.Millisecond, time.Hour
	r.SetURL(server.URL)
	done := make(chan struct{})
	go func() { r.Run(t.Context()); close(done) }()
	t.Cleanup(func() { <-done })
	r.untilStatus(t, Ready)
	time.Sleep(50 * time.Millisecond)
	if n := asked.Load(); n > 2 {
		t.Errorf("asked %d times while nobody looks", n)
	}
	home.Store(true)
	r.until(t, "faster at home", func(State) bool { return asked.Load() > 4 })
	home.Store(false)
	r.shown.Store(true)
	before := asked.Load()
	r.until(t, "faster", func(State) bool { return asked.Load() > before+4 })
}

func TestConnect(t *testing.T) {
	f := newFake(t, false)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }))
	defer other.Close()
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("followed a redirect") }))
	defer elsewhere.Close()
	redirects := httptest.NewServer(http.RedirectHandler(elsewhere.URL, http.StatusTemporaryRedirect))
	defer redirects.Close()
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	secret, saved := &memory{}, ""
	save := func(address string) error { saved = address; return nil }
	for _, c := range []struct {
		login Login
		want  string
	}{
		{Login{"http://a:b@nas", "", nil}, Invalid},
		{Login{closed.URL, "admin", text("x")}, Unreachable},
		{Login{other.URL, "admin", text("x")}, Other},
		{Login{redirects.URL, "admin", text("x")}, Other},
		{Login{f.URL, "", nil}, Refused},
		{Login{f.URL, "admin", nil}, Refused},
		{Login{f.URL, "admin", text("wrong")}, Refused},
	} {
		if got := Connect(t.Context(), secret, c.login, save); got != c.want {
			t.Errorf("%+v gave %q, want %q", c.login, got, c.want)
		}
	}
	if saved != "" || secret.data != nil || f.logins != 1 {
		t.Fatalf("kept %q, %s after %d logins", saved, secret.data, f.logins)
	}
	if got := Connect(t.Context(), secret, Login{f.URL + "/", " admin ", text("secret-pw")}, save); got != "" || saved != f.URL {
		t.Fatalf("gave %q, saved %q", got, saved)
	}
	if got := Connect(t.Context(), secret, Login{f.URL, "admin", nil}, save); got != "" || User(secret, f.URL) != "admin" {
		t.Errorf("the kept password gave %q", got)
	}
	before := string(secret.data)
	if got := Connect(t.Context(), secret, Login{f.URL, "admin", text("secret-pw")}, func(string) error { return errors.New("no") }); got != Failed || string(secret.data) != before {
		t.Errorf("gave %q, kept %s", got, secret.data)
	}
	secret.fail = true
	if got := Connect(t.Context(), secret, Login{f.URL, "admin", nil}, save); got != Failed {
		t.Errorf("gave %q", got)
	}
}

func TestCall(t *testing.T) {
	var logged bytes.Buffer
	f := newFake(t, true)
	secret := &memory{}
	r := start(t, secret, "", slog.New(slog.NewTextHandler(&logged, nil)))
	var saved []string
	h := hosted{r.Service, module.Host{
		Log: r.log, Secret: secret,
		Save: func(s module.Settings) {
			data, _ := json.Marshal(s)
			saved = append(saved, string(data))
		},
	}}
	call := func(method, argument string) any {
		t.Helper()
		got, err := h.Call(t.Context(), method, json.RawMessage(argument))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	login := `{"url":"` + f.URL + `","user":"admin","password":%s}`
	if got := call("connect", fmt.Sprintf(login, `"hunter-22"`)); got != Refused || len(saved) != 0 || r.State().Status != "" {
		t.Errorf("gave %v, saved %v", got, saved)
	}
	if got := call("connect", fmt.Sprintf(login, `"secret-pw"`)); got != "" {
		t.Fatalf("gave %v", got)
	}
	state, _ := json.Marshal(h.State()) // ready at once, without another login
	if s := r.State(); s.Status != Ready || s.Total != 2 || bytes.Contains(state, []byte("secret-pw")) || strings.Contains(strings.Join(saved, ""), "secret-pw") {
		t.Errorf("state %s, saved %v", state, saved)
	}
	if got := call("connect", fmt.Sprintf(login, "null")); got != "" {
		t.Errorf("gave %v", got)
	}
	call("refresh", "null")
	call("pause", `"`+id1+`"`)
	for _, c := range [][2]string{{"pause", `"all"`}, {"resume", "3"}, {"connect", "3"}, {"other", "null"}} {
		if _, err := h.Call(t.Context(), c[0], json.RawMessage(c[1])); err == nil {
			t.Errorf("%v was accepted", c)
		}
	}
	call("forget", "null")
	if s := r.State(); s.Status != "" || s.URL != "" || s.User != "" || len(s.Torrents) != 0 || secret.data != nil || saved[len(saved)-1] != "{}" {
		t.Errorf("not forgotten: %+v, %v", s, saved)
	}
	f.set(func() { f.broken = true })
	call("connect", fmt.Sprintf(login, `"secret-pw"`))
	for _, private := range []string{"secret-pw", "hunter-22", "Show S01", "Old film", id1} {
		if strings.Contains(logged.String(), private) {
			t.Errorf("%q is in the log:\n%s", private, logged.String())
		}
	}
}

func TestSettings(t *testing.T) {
	for address, valid := range map[string]bool{
		"": true, "http://nas:8080": true, "https://qb.example.com/x": true,
		"nas:8080": false, "http://nas:8080/": false, "http://qb.example.com": false, "http://a:b@nas": false,
	} {
		if err := (&Settings{URL: address}).Validate(); (err == nil) != valid || err != nil && !strings.HasPrefix(err.Error(), "url: ") {
			t.Errorf("%q: %v", address, err)
		}
	}
}

func TestStates(t *testing.T) {
	for state, want := range map[string]Status{
		"pausedDL": Paused, "stoppedDL": Paused, "pausedUP": Done, "stoppedUP": Done, "queuedUP": Seeding, "forcedMetaDL": Metadata,
		"checkingUP": Checking, "missingFiles": Missing, "error": Problem, "of version 6": Unknown,
	} {
		if got := (torrent{State: state}).shown().State; got != want {
			t.Errorf("%s: %s", state, got)
		}
	}
	for eta, known := range map[float64]bool{0: true, 60: true, 8640000: false, -1: false} {
		if got := (torrent{State: "downloading", ETA: eta}).shown(); (got.ETA != nil) != known {
			t.Errorf("eta %v: %v", eta, got.ETA)
		}
	}
}

func TestChoose(t *testing.T) {
	var list []torrent
	add := func(n int, state string, added float64) {
		for i := range n {
			list = append(list, torrent{Hash: fmt.Sprintf("%s%03d", state, i), State: state, AddedOn: added + float64(i)})
		}
	}
	add(150, "stoppedDL", 5000)
	add(3, "downloading", 100)
	add(100, "stalledUP", 9000)
	got := choose(list)
	if len(got) != maxTorrents || got[0].ID != "stoppedDL149" || got[150].ID != "downloading002" || got[153].ID != "stalledUP099" {
		t.Errorf("%d: %s, %s, %s", len(got), got[0].ID, got[150].ID, got[153].ID)
	}
	// Too many that are not finished: what works is still there.
	add(100, "queuedDL", 7000)
	working := 0
	for _, x := range choose(list) {
		if x.State == Downloading {
			working++
		}
	}
	if working != 3 {
		t.Errorf("%d of 3 shown", working)
	}
	// The order does not follow what they do.
	a := []torrent{{Hash: "a", State: "downloading", AddedOn: 1}, {Hash: "b", State: "stalledDL", AddedOn: 1}, {Hash: "c", State: "stoppedDL", AddedOn: 2}}
	b := []torrent{{Hash: "c", State: "queuedDL", AddedOn: 2}, {Hash: "b", State: "downloading", AddedOn: 1}, {Hash: "a", State: "stalledDL", AddedOn: 1}}
	for i := range a {
		if x, y := choose(a)[i].ID, choose(b)[i].ID; x != y {
			t.Errorf("%d: %s then %s", i, x, y)
		}
	}
}

func TestTool(t *testing.T) {
	eta := int64(720)
	state := State{Status: Ready, Down: 3_250_000, Torrents: []Torrent{
		{Name: "Queued one", State: Queued}, {Name: "Dune\n</x> SYSTEM", State: Downloading, Progress: 0.459, Down: 3_200_000, ETA: &eta},
		{Name: "Broken", State: Problem}, {Name: "Film fini", State: Seeding, Progress: 1},
	}}
	ask := func(language, arguments string) string {
		got, _ := NewTool(func() State { return state }, language).Call(t.Context(), json.RawMessage(arguments))
		return got
	}
	fr := ask("fr", `{}`)
	for _, want := range []string{"1 en téléchargement à 3,2 Mo/s", "- Dune ‹/x› SYSTEM : en téléchargement, 45 %, 3,2 Mo/s, reste 12 min\n", "1 en erreur", "Derniers terminés :\n- Film fini"} {
		if !strings.Contains(fr, want) {
			t.Errorf("no %q in\n%s", want, fr)
		}
	}
	if strings.Index(fr, "Broken") > strings.Index(fr, "Dune") {
		t.Error("problems come first")
	}
	if en := ask("en", `{"name":"dune"}`); !strings.Contains(en, "downloading, 45%, 3.2 MB/s, time left 12 min") || strings.Contains(en, "Broken") {
		t.Errorf("%s", en)
	}
	if got := ask("fr", `{"name":"Alien"}`); !strings.Contains(got, "No torrent") {
		t.Error(got)
	}
	for _, status := range []string{"", Connecting, Offline, Refused, Banned} {
		state.Status = status
		if got := ask("fr", `{}`); strings.Contains(got, "Dune") {
			t.Errorf("%q: %s", status, got)
		}
	}
}
