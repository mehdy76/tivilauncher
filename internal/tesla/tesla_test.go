package tesla

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/teslamotors/vehicle-command/pkg/protocol"
	"github.com/teslamotors/vehicle-command/pkg/vehicle"

	"tivilauncher/internal/module"
)

type memory struct {
	mu   sync.Mutex
	data []byte
}

func (m *memory) Load() ([]byte, error)  { m.mu.Lock(); defer m.mu.Unlock(); return m.data, nil }
func (m *memory) Save(data []byte) error { m.mu.Lock(); defer m.mu.Unlock(); m.data = data; return nil }
func (m *memory) Delete() error          { return m.Save(nil) }

// fakeTesla is the servers of Tesla, a car and the site of the user.
type fakeTesla struct {
	mu      sync.Mutex
	asleep  bool
	cached  bool // the car has a cached state
	expired bool // the refresh token is
	refresh string
	keyFile string
	asked   []string
	sent    []order
	fails   error
}

const data = `{"response":{"charge_state":{"battery_level":72,"charge_limit_soc":80,"battery_range":200.5,"charging_state":"Charging","minutes_to_full_charge":45},
	"climate_state":{"inside_temp":18.5,"outside_temp":null,"is_climate_on":false,"driver_temp_setting":21,"min_avail_temp":15,"max_avail_temp":28,"seat_heater_left":2,"seat_heater_rear_right":1},
	"gui_settings":{"gui_distance_units":"km/hr"}}}`

func (f *fakeTesla) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	what := r.Method + " " + r.URL.Path
	f.asked = append(f.asked, what)
	reply := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	switch {
	case r.URL.Host == "car.example.com":
		return reply(200, f.keyFile)
	case r.URL.String() == tokenAt:
		_ = r.ParseForm()
		switch r.PostForm.Get("grant_type") {
		case "client_credentials":
			if r.PostForm.Get("client_secret") != "good-secret" {
				return reply(401, `{}`)
			}
			return reply(200, `{"access_token":"partner","expires_in":28800}`)
		case "authorization_code":
			if r.PostForm.Get("code") != "the-code" || r.PostForm.Get("redirect_uri") != backTo {
				return reply(400, `{}`)
			}
		case "refresh_token":
			if f.expired || r.PostForm.Get("refresh_token") != f.refresh {
				return reply(401, `{"error":"login_required"}`)
			}
		}
		f.refresh += "+"
		return reply(200, `{"access_token":"access","refresh_token":"`+f.refresh+`","expires_in":28800}`)
	case r.URL.Host != "fleet-api.prd.eu.vn.cloud.tesla.com":
		return nil, errors.New("unexpected " + r.URL.Host)
	}
	want := "Bearer access"
	if r.URL.Path == "/api/1/partner_accounts" {
		want = "Bearer partner"
	}
	if r.Header.Get("Authorization") != want {
		return reply(401, `{}`)
	}
	switch what {
	case "POST /api/1/partner_accounts":
		return reply(200, `{"response":{}}`)
	case "GET /api/1/users/region":
		return reply(200, `{"response":{"region":"eu","fleet_api_base_url":"`+europe+`"}}`)
	case "GET /api/1/vehicles":
		return reply(200, `{"response":[{"vin":"VIN1","display_name":"Zoé"},{"vin":"VIN2","display_name":"Autre"}]}`)
	case "GET /api/1/vehicles/VIN1/vehicle_data":
		if f.asleep {
			return reply(408, `{}`)
		}
		return reply(200, data)
	case "GET /api/1/vehicles/VIN1/vehicle_data_cached":
		if !f.cached {
			return reply(404, `{}`)
		}
		return reply(200, strings.Replace(data, "72", "70", 1))
	case "POST /api/1/vehicles/VIN1/wake_up":
		f.asleep = false
		return reply(200, `{"response":{"state":"asleep"}}`)
	case "GET /api/1/vehicles/VIN1":
		return reply(200, `{"response":{"state":"online"}}`)
	}
	return reply(404, `{}`)
}

func (f *fakeTesla) count(what string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.asked {
		if a == what {
			n++
		}
	}
	return n
}

func start(t *testing.T, f *fakeTesla, k kept) (*Service, *memory) {
	t.Helper()
	m := &memory{}
	if k.Client != "" {
		m.data, _ = json.Marshal(k)
	}
	s := newService(module.Host{
		Log: slog.New(slog.DiscardHandler), Changed: func() {}, Secret: m,
		Shown: func() bool { return false }, AtHome: func() bool { return true },
	})
	folder := t.TempDir()
	s.client, s.pause, s.folder = newClient(f), time.Millisecond, func() (string, error) { return folder, nil }
	s.open = func(string) error { t.Error("a browser opened"); return nil }
	s.drive = func(_ context.Context, _ kept, token string, o order) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if token != "access" {
			t.Errorf("token %q", token)
		}
		if f.asleep {
			return failed(isAsleep, "asleep")
		}
		if f.fails == nil {
			f.sent = append(f.sent, o)
		}
		return f.fails
	}
	return s, m
}

func ready(f *fakeTesla) kept {
	f.refresh = "r"
	return kept{Client: "client-id", ClientSecret: "good-secret", Domain: "car.example.com", Key: make([]byte, 32), Base: europe, Refresh: "r", VIN: "VIN1", Cars: []named{{"VIN1", "Zoé"}}}
}

func call(t *testing.T, s *Service, method, argument string) string {
	t.Helper()
	answer, err := s.Call(t.Context(), method, json.RawMessage(argument))
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return answer.(string)
}

func TestSignIn(t *testing.T) {
	f := &fakeTesla{}
	s, m := start(t, f, kept{})
	if got := call(t, s, "signin", `{}`); got != notReady {
		t.Errorf("answered %q", got)
	}
	for field, value := range map[string]string{"domain": "https://Car.Example.com/", "client": "client-id", "secret": "wrong-secret"} {
		if got := call(t, s, "set", `{"field":"`+field+`","value":"`+value+`"}`); got != "" {
			t.Errorf("%s: %q", field, got)
		}
	}
	if got := call(t, s, "set", `{"field":"domain","value":"not a domain"}`); got != badValue {
		t.Errorf("answered %q", got)
	}
	path := call(t, s, "key", `null`)
	if got := call(t, s, "signin", `{}`); got != badKeyFile {
		t.Errorf("answered %q", got)
	}
	file, err := os.ReadFile(path)
	if err != nil || filepath.Base(path) != "com.tesla.3p.public-key.pem" || !strings.HasPrefix(string(file), "-----BEGIN PUBLIC KEY-----") {
		t.Fatalf("%s: %q, %v", path, file, err)
	}
	f.keyFile = strings.ReplaceAll(string(file), "\n", "\r\n")
	if got := call(t, s, "signin", `{}`); got != badClient {
		t.Errorf("answered %q", got)
	}
	call(t, s, "set", `{"field":"secret","value":"good-secret"}`)

	opened := make(chan string, 1)
	s.open = func(address string) error { opened <- address; return nil }
	if got := call(t, s, "signin", `{}`); got != "" {
		t.Fatalf("answered %q", got)
	}
	u, _ := url.Parse(<-opened)
	if u.Host != "auth.tesla.com" || u.Query().Get("redirect_uri") != backTo || strings.Contains(u.RawQuery, "secret") {
		t.Errorf("opened %s", u)
	}
	if !s.State().(State).Signing {
		t.Error("not waiting")
	}
	get := func(query string) int {
		r, err := http.Get("http://" + backAt + "/callback?" + query) //nolint:noctx // of a test
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		return r.StatusCode
	}
	if got := get("state=forged&code=the-code"); got != 400 {
		t.Errorf("a forged answer got %d", got)
	}
	if got := get("state=" + u.Query().Get("state") + "&code=the-code"); got != 200 {
		t.Errorf("answered %d", got)
	}
	for range 200 {
		if state := s.State().(State); state.SignedIn && !state.Signing {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	state := s.State().(State)
	if !state.SignedIn || state.Signing || state.Problem != "" || !slices.Equal(state.Cars, []string{"Zoé", "Autre"}) {
		t.Errorf("state %+v", state)
	}
	shown, _ := json.Marshal(state)
	for _, hidden := range []string{"good-secret", "client-id", "VIN1", "access", `"+"`} {
		if strings.Contains(string(shown), hidden) {
			t.Errorf("the page knows %q: %s", hidden, shown)
		}
	}
	// Another identifier is another application: the account has to sign in again.
	if call(t, s, "set", `{"field":"client","value":"another-id"}`); s.State().(State).SignedIn {
		t.Error("still signed in")
	}
	if call(t, s, "forget", `null`); m.data != nil || s.State().(State).Key {
		t.Errorf("kept %s", m.data)
	}
}

func TestSignInFromAPhone(t *testing.T) {
	f := &fakeTesla{}
	k := ready(f)
	k.signOut()
	k.Key, _ = newKey()
	f.keyFile = func() string { data, _ := k.publicPEM(); return string(data) }()
	s, _ := start(t, f, k)
	if got := call(t, s, "code", `{"value":"http://localhost:47391/callback?code=the-code&state="}`); got != notReady {
		t.Errorf("a code that nobody waits for: %q", got)
	}
	answer, err := s.Call(t.Context(), "signinhere", json.RawMessage(`{}`))
	if err != nil || answer.(Page).Problem != "" {
		t.Fatalf("answered %+v, %v", answer, err)
	}
	u, _ := url.Parse(answer.(Page).URL)
	if got := call(t, s, "code", `{"value":"http://localhost:47391/callback?code=the-code&state=forged"}`); got != badValue {
		t.Errorf("a forged answer: %q", got)
	}
	if got := call(t, s, "code", `{"value":" http://localhost:47391/callback?code=the-code&state=`+u.Query().Get("state")+`"}`); got != "" {
		t.Errorf("answered %q", got)
	}
	for range 200 {
		if s.State().(State).SignedIn {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("state %+v", s.State())
}

func TestReading(t *testing.T) {
	f := &fakeTesla{cached: true}
	s, m := start(t, f, ready(f))
	s.follow(t.Context())
	if car := s.State().(State).Car; car == nil || car.Battery != 70 || f.count("GET /api/1/vehicles/VIN1/vehicle_data") != 0 {
		t.Fatalf("the home screen must only read the cached state: %+v, %q", car, f.asked)
	}
	if !strings.Contains(string(m.data), `"refresh":"r+"`) {
		t.Errorf("the next refresh token is lost: %s", m.data)
	}
	if got := call(t, s, "refresh", `{}`); got != "" {
		t.Errorf("answered %q", got)
	}
	car := s.State().(State).Car
	if car.Battery != 72 || car.Miles || car.Charging != "Charging" || car.Minutes != 45 || *car.Inside != 18.5 || car.Outside != nil || car.Driver != 2 || car.Rear != 1 {
		t.Errorf("car %+v", car)
	}
	f.asleep = true
	if got := call(t, s, "refresh", `{}`); got != "" || !s.State().(State).Asleep || f.count("POST /api/1/vehicles/VIN1/wake_up") != 0 {
		t.Errorf("answered %q, %+v", got, s.State())
	}
	if got := call(t, s, "refresh", `{"wake":true}`); got != "" || s.State().(State).Asleep || f.count("POST /api/1/vehicles/VIN1/wake_up") != 1 {
		t.Errorf("answered %q, %+v", got, s.State())
	}
}

func TestNoCachedState(t *testing.T) {
	f := &fakeTesla{}
	s, _ := start(t, f, ready(f))
	s.follow(t.Context())
	s.follow(t.Context())
	if car := s.State().(State).Car; car == nil || car.Battery != 72 || f.count("GET /api/1/vehicles/VIN1/vehicle_data") != 1 {
		t.Errorf("car %+v, %q", car, f.asked)
	}
}

func TestExpiredAccount(t *testing.T) {
	f := &fakeTesla{expired: true}
	s, _ := start(t, f, ready(f))
	s.follow(t.Context())
	s.cached = time.Time{}
	s.follow(t.Context())
	if state := s.State().(State); state.Problem != signInAgain || f.count("POST /oauth2/v3/token") != 1 {
		t.Errorf("state %+v, %q", state, f.asked)
	}
}

func TestOrders(t *testing.T) {
	f := &fakeTesla{}
	s, _ := start(t, f, ready(f))
	call(t, s, "refresh", `{}`)
	for _, wrong := range []string{`{"target":50}`, `{"driver":4}`, `{"rear":-1}`, `{}`} {
		if got := call(t, s, "command", wrong); got != badValue {
			t.Errorf("%s: %q", wrong, got)
		}
	}
	// Seats only heat with the climate.
	if got := call(t, s, "command", `{"driver":3}`); got != "" || len(f.sent) != 1 || f.sent[0].climate == nil || !*f.sent[0].climate {
		t.Errorf("answered %q, sent %+v", got, f.sent)
	}
	if car := s.State().(State).Car; car.Driver != 3 || !car.Climate {
		t.Errorf("car %+v", car)
	}
	if call(t, s, "command", `{"driver":0}`); f.sent[1].climate != nil {
		t.Error("the climate was asked for a seat that stops")
	}
	// It wakes up once, then does it.
	f.asleep = true
	if got := call(t, s, "command", `{"climate":false}`); got != "" || f.count("POST /api/1/vehicles/VIN1/wake_up") != 1 || len(f.sent) != 3 {
		t.Errorf("answered %q, sent %d", got, len(f.sent))
	}
	f.fails = failed(notPaired, "unknown key")
	if got := call(t, s, "command", `{"climate":true}`); got != notPaired || s.State().(State).Car.Climate || s.State().(State).Busy != "" {
		t.Errorf("answered %q, %+v", got, s.State())
	}
}

func TestSeats(t *testing.T) {
	two, none := 2, 0
	seats := order{rear: &two, driver: &none}.seats()
	if len(seats) != 4 || seats[vehicle.SeatSecondRowCenter] != vehicle.LevelMed || seats[vehicle.SeatFrontLeft] != vehicle.LevelOff {
		t.Errorf("seats %v", seats)
	}
}

func TestKey(t *testing.T) {
	key, err := newKey()
	if err != nil || protocol.UnmarshalECDHPrivateKey(key) == nil {
		t.Errorf("the library of Tesla does not take the key: %v", err)
	}
}
