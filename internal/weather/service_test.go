package weather

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const answer = `{"utc_offset_seconds":3600,"timezone":"Europe/Paris",
"current":{"time":"2026-12-26T16:30","temperature_2m":9.7,"apparent_temperature":7.0,"relative_humidity_2m":84,
"wind_speed_10m":13.4,"wind_direction_10m":204,"precipitation":0.00,"is_day":0,"weather_code":3,
"wind_gusts_10m":30,"pressure_msl":1024.5,"cloud_cover":100,"dew_point_2m":5.8,"visibility":35680,"uv_index":0},
"hourly":{"time":["2026-12-26T16:00","2026-12-26T17:00"],"temperature_2m":[9.6,null],"precipitation":[0,0.8],
"precipitation_probability":[0,90],"is_day":[1,0],"weather_code":[3,61],"apparent_temperature":[7,6],
"wind_speed_10m":[10,11],"wind_gusts_10m":[20,21],"wind_direction_10m":[200,210],"uv_index":[0.5,null]},
"daily":{"time":["2026-12-26","2026-12-27"],"weather_code":[61,1234],"temperature_2m_min":[9.0,7.6],
"temperature_2m_max":[10.6,10.7],"precipitation_probability_max":[90,null],
"sunrise":["2026-12-26T08:43",null],"sunset":["2026-12-26T16:59"],"precipitation_sum":[0.6,10.2],
"snowfall_sum":[0,1.5],"wind_speed_10m_max":[13.7,14.1],"wind_gusts_10m_max":[29.2,28.8],
"wind_direction_10m_dominant":[258,266],"uv_index_max":[1.2,1],"sunshine_duration":[4641.23,null],
"apparent_temperature_min":[6.1,4],"apparent_temperature_max":[8.2,9],"relative_humidity_2m_mean":[86,null],
"pressure_msl_mean":[1021.3,1019],"visibility_mean":[24000,18000],"cloud_cover_mean":[97,60]}}`

const airAnswer = `{"current":{"time":"2026-12-26T16:00","european_aqi":42,"pm2_5":8.1,"pm10":12,
"nitrogen_dioxide":20.5,"ozone":31,"alder_pollen":0.5,"birch_pollen":0,"grass_pollen":3,"mugwort_pollen":null,
"olive_pollen":0.5},
"hourly":{"time":["2026-12-26T09:00","2026-12-26T17:00","2026-12-26T16:00","2026-12-28T00:00"],
"european_aqi":[70,30,42,99]}}`

func serveAir(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(airAnswer)) }

var paris = Place{Name: "Paris", Latitude: 48.85341, Longitude: 2.3488, Timezone: "Europe/Paris"}

// start runs a service against fake servers, one for the air, which answers
// airAnswer unless told otherwise; changes receives one value per call.
func start(t *testing.T, handler http.HandlerFunc, air ...http.HandlerFunc) (*Service, chan struct{}) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	airServer := httptest.NewServer(append(air, serveAir)[0])
	t.Cleanup(airServer.Close)
	changes := make(chan struct{}, 100)
	s := New(nil, func() { changes <- struct{}{} })
	s.client.forecastURL, s.client.searchURL, s.client.airURL = server.URL, server.URL, airServer.URL
	s.retry = time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("Run did not stop")
		}
	})
	return s, changes
}

func waitFor(t *testing.T, s *Service, changes chan struct{}, ok func(State) bool) State {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		if state := s.State(); ok(state) {
			return state
		}
		select {
		case <-changes:
		case <-deadline:
			t.Fatalf("still %+v", s.State())
		}
	}
}

func received(s State) bool { return s.Forecast != nil }

func TestForecast(t *testing.T) {
	queries := make(chan *http.Request, 10)
	airQueries := make(chan *http.Request, 10)
	s, changes := start(t, func(w http.ResponseWriter, r *http.Request) {
		queries <- r
		_, _ = w.Write([]byte(answer))
	}, func(w http.ResponseWriter, r *http.Request) {
		airQueries <- r
		serveAir(w, r)
	})
	if err := s.SetPlace(&paris); err != nil {
		t.Fatal(err)
	}
	f := waitFor(t, s, changes, received).Forecast

	r := <-queries
	q := r.URL.Query()
	if q.Get("latitude") != "48.85" || q.Get("longitude") != "2.35" || q.Get("timezone") != "Europe/Paris" {
		t.Errorf("query %v", q)
	}
	if strings.Contains(r.URL.RawQuery, "Paris&") || r.UserAgent() != userAgent {
		t.Errorf("sent %q as %q", r.URL.RawQuery, r.UserAgent())
	}
	now := f.Current
	if now.Temperature != 9.7 || *now.Apparent != 7 || *now.Humidity != 84 || *now.WindSpeed != 13.4 ||
		*now.WindDirection != 204 || *now.Precipitation != 0 || now.Day || now.Condition != Cloudy {
		t.Errorf("current %+v", now)
	}
	if f.Updated.IsZero() || f.UTCOffset != 3600 || f.Timezone != "Europe/Paris" {
		t.Errorf("forecast %+v", f)
	}
	if len(f.Hourly) != 2 || f.Hourly[1].Temperature != nil || *f.Hourly[1].Probability != 90 ||
		f.Hourly[1].Condition != Rain || f.Hourly[1].Day {
		t.Errorf("hourly %+v", f.Hourly)
	}
	if len(f.Daily) != 2 || f.Daily[0].Sunrise != "2026-12-26T08:43" || f.Daily[0].Sunset != "2026-12-26T16:59" ||
		f.Daily[1].Sunrise != "" || f.Daily[1].Sunset != "" || f.Daily[1].Probability != nil ||
		f.Daily[1].Condition != Unknown || *f.Daily[1].Max != 10.7 {
		t.Errorf("daily %+v", f.Daily)
	}
	if *now.Gusts != 30 || *now.Pressure != 1024.5 || *now.Clouds != 100 || *now.DewPoint != 5.8 ||
		*now.Visibility != 35680 || *now.UV != 0 {
		t.Errorf("current %+v", now)
	}
	if h := f.Hourly[0]; *h.Apparent != 7 || *h.WindSpeed != 10 || *h.Gusts != 20 || *h.WindDirection != 200 ||
		*h.UV != 0.5 || f.Hourly[1].UV != nil {
		t.Errorf("hourly %+v", f.Hourly)
	}
	if d := f.Daily[0]; *d.Precipitation != 0.6 || *d.Snowfall != 0 || *d.WindSpeed != 13.7 || *d.Gusts != 29.2 ||
		*d.WindDirection != 258 || *d.UV != 1.2 || *d.Sunshine != 4641.23 || f.Daily[1].Sunshine != nil {
		t.Errorf("daily %+v", f.Daily)
	}
	if d := f.Daily[0]; *d.ApparentMin != 6.1 || *d.ApparentMax != 8.2 || *d.Humidity != 86 || *d.Pressure != 1021.3 ||
		*d.Visibility != 24000 || *d.Clouds != 97 || f.Daily[1].Humidity != nil {
		t.Errorf("daily %+v", f.Daily)
	}

	q = (<-airQueries).URL.Query()
	if q.Get("latitude") != "48.85" || q.Get("longitude") != "2.35" || q.Get("timezone") != "Europe/Paris" ||
		q.Get("forecast_days") != "7" || q.Get("hourly") != "european_aqi" || q.Has("daily") || q.Has("forecast_hours") {
		t.Errorf("air query %v", q)
	}
	air := f.Air
	if air == nil || *air.AQI != 42 || *air.PM25 != 8.1 || *air.PM10 != 12 || *air.NO2 != 20.5 || *air.Ozone != 31 ||
		!slices.Equal(air.Pollens, []Pollen{{"grass", 3}, {"alder", 0.5}, {"olive", 0.5}}) {
		t.Fatalf("air %+v", air)
	}
	// By time, not by position; the highest of the date, or none.
	if *f.Hourly[0].AQI != 42 || *f.Hourly[1].AQI != 30 || *f.Daily[0].AQI != 70 || f.Daily[1].AQI != nil {
		t.Errorf("aqi %+v %+v", f.Hourly, f.Daily)
	}
}

func TestAirUnavailable(t *testing.T) {
	for name, air := range map[string]http.HandlerFunc{
		"error": func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) },
		"empty": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{}`)) },
		"slow":  func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() },
	} {
		t.Run(name, func(t *testing.T) {
			s, changes := start(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(answer))
			}, air)
			s.client.airTimeout = 50 * time.Millisecond
			_ = s.SetPlace(&paris)
			state := waitFor(t, s, changes, received)
			f := state.Forecast
			if state.Failed || f.Air != nil || f.Hourly[0].AQI != nil || f.Daily[0].AQI != nil {
				t.Errorf("state %+v %+v", state, f)
			}
		})
	}
}

// Stopping does not wait for the air.
func TestStopDuringAir(t *testing.T) {
	arrived := make(chan struct{}, 1)
	s, _ := start(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(answer))
	}, func(_ http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-r.Context().Done()
	})
	s.client.airTimeout = time.Hour
	_ = s.SetPlace(&paris)
	<-arrived
}

func TestMissingFields(t *testing.T) {
	var body atomic.Value
	body.Store(`{"current":{"time":"2026-12-26T16:30","temperature_2m":1}}`)
	s, changes := start(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body.Load().(string)))
	})
	_ = s.SetPlace(&paris)
	f := waitFor(t, s, changes, received).Forecast
	if f.Current.Condition != Unknown || f.Current.Apparent != nil || !f.Current.Day ||
		f.Hourly == nil || len(f.Hourly) != 0 || f.Daily == nil {
		t.Errorf("forecast %+v", f)
	}
	// Without a temperature, the last good forecast stays.
	body.Store(`{}`)
	s.Refresh()
	state := waitFor(t, s, changes, func(s State) bool { return s.Failed })
	if state.Forecast != f {
		t.Errorf("forecast %+v", state.Forecast)
	}
}

func TestErrorThenRecovery(t *testing.T) {
	var broken atomic.Bool
	var requests atomic.Int32
	broken.Store(true)
	s, changes := start(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		if broken.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(answer))
	})
	_ = s.SetPlace(&paris)
	waitFor(t, s, changes, func(s State) bool { return s.Failed && s.Forecast == nil })
	broken.Store(false) // the retries find it again by themselves
	waitFor(t, s, changes, func(s State) bool { return !s.Failed && s.Forecast != nil })
	if requests.Load() < 2 {
		t.Errorf("%d requests", requests.Load())
	}
}

func TestChangeDuringRequest(t *testing.T) {
	arrived := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	s, changes := start(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("latitude") == "48.85" {
			once.Do(func() { close(arrived) })
			<-release
			_, _ = w.Write([]byte(strings.Replace(answer, "9.7", "1", 1)))
			return
		}
		_, _ = w.Write([]byte(answer))
	})
	t.Cleanup(func() { close(release) }) // before the server closes

	_ = s.SetPlace(&paris)
	<-arrived
	_ = s.SetPlace(&Place{Name: "Lyon", Latitude: 45.75, Longitude: 4.85})
	state := waitFor(t, s, changes, received)
	if state.Place.Name != "Lyon" || state.Forecast.Current.Temperature != 9.7 || state.Failed {
		t.Errorf("state %+v %+v", state, state.Forecast)
	}
}

func TestPlaces(t *testing.T) {
	var requests atomic.Int32
	s, changes := start(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(answer))
	})
	s.Refresh()
	_ = s.SetPlace(nil)
	if err := s.SetPlace(&Place{Latitude: math.NaN()}); err == nil {
		t.Error("NaN accepted")
	}
	time.Sleep(20 * time.Millisecond)
	if n := requests.Load(); n != 0 || s.State().Place != nil {
		t.Fatalf("%d requests without a place", n)
	}

	_ = s.SetPlace(&paris)
	waitFor(t, s, changes, received)
	// Another name for the same location keeps the forecast.
	renamed := paris
	renamed.Name = "Home"
	_ = s.SetPlace(&renamed)
	if state := s.State(); state.Forecast == nil || state.Place.Name != "Home" || requests.Load() != 1 {
		t.Errorf("state %+v", state)
	}
	_ = s.SetPlace(nil)
	if state := s.State(); state.Forecast != nil || state.Place != nil {
		t.Errorf("state %+v", state)
	}
}

func TestSearch(t *testing.T) {
	var requests atomic.Int32
	s, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		switch q := r.URL.Query(); q.Get("name") {
		case "Paris":
			if q.Get("language") != "fr" || q.Get("count") != "10" {
				t.Errorf("query %v", q)
			}
			_, _ = w.Write([]byte(`{"results":[
{"name":"Paris","latitude":48.85341,"longitude":2.3488,"timezone":"Europe/Paris","country":"France","admin1":"Île-de-France","admin2":"Paris"},
{"name":"Paris","latitude":33.66094,"longitude":-95.55551,"country":"États-Unis","admin1":"Texas"},
{"name":"Nowhere"}]}`))
		case "zzz":
			_, _ = w.Write([]byte(`{"generationtime_ms":0.04}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	ctx := context.Background()
	places, err := s.Search(ctx, " Paris ", "fr-FR")
	if err != nil || len(places) != 2 || places[0].Region != "Île-de-France" || places[0].District != "Paris" ||
		places[1].Country != "États-Unis" {
		t.Errorf("%+v %v", places, err)
	}
	if places, err := s.Search(ctx, "zzz", ""); err != nil || places == nil || len(places) != 0 {
		t.Errorf("%+v %v", places, err)
	}
	if _, err := s.Search(ctx, "bad", ""); err == nil {
		t.Error("no error")
	}
	before := requests.Load()
	if places, err := s.Search(ctx, " é ", "fr"); err != nil || len(places) != 0 || requests.Load() != before {
		t.Errorf("short query: %+v %v", places, err)
	}
	s.client.searchURL = "http://127.0.0.1:1"
	if _, err := s.Search(ctx, "secret", ""); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error %v", err)
	}
}

func TestCondition(t *testing.T) {
	for code, want := range map[float64]Condition{
		0: Clear, 1: PartlyCloudy, 2: PartlyCloudy, 3: Cloudy, 48: Fog, 55: Drizzle, 57: FreezingRain,
		65: Rain, 67: FreezingRain, 77: Snow, 82: Showers, 86: SnowShowers, 99: Thunderstorm,
		4: Unknown, -1: Unknown, 1000: Unknown,
	} {
		if got := condition(&code); got != want {
			t.Errorf("%v: %v", code, got)
		}
	}
}

// A place chosen before Run starts is asked once.
func TestOnceAtStart(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	s := New(nil, nil)
	air := httptest.NewServer(http.HandlerFunc(serveAir))
	defer air.Close()
	s.client.forecastURL, s.client.airURL = server.URL, air.URL
	_ = s.SetPlace(&paris)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	s.Run(ctx)
	if n := requests.Load(); n != 1 {
		t.Errorf("%d requests", n)
	}
}
