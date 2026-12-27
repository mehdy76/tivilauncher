package weather

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"tivilauncher/internal/module"
)

func TestSettings(t *testing.T) {
	for document, valid := range map[string]bool{
		`{}`: true,
		`{"place":{"name":"Paris","latitude":48.8,"longitude":2.3}}`: true,
		`{"place":{"latitude":48.8,"longitude":2.3}}`:                false,
		`{"place":{"name":"Paris","latitude":148,"longitude":2.3}}`:  false,
	} {
		settings := Module.Settings()
		if err := json.Unmarshal([]byte(document), settings); err != nil {
			t.Fatal(err)
		}
		if err := settings.Validate(); (err == nil) != valid {
			t.Errorf("%s: %v", document, err)
		}
	}
}

func TestCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if name, language := r.URL.Query().Get("name"), r.URL.Query().Get("language"); name != "Paris" || language != "en" {
			t.Errorf("searched %q in %q", name, language)
		}
		_, _ = w.Write([]byte(`{"results":[{"name":"Paris","latitude":48.8,"longitude":2.3,"timezone":"Europe/Paris"}]}`))
	}))
	defer server.Close()
	var saved []module.Settings
	h := hosted{New(slog.New(slog.DiscardHandler), func() {}), module.Host{
		Log:      slog.New(slog.DiscardHandler),
		Language: func() string { return "en" },
		Save:     func(s module.Settings) { saved = append(saved, s) },
	}}
	h.service.client.searchURL = server.URL

	found, err := h.Call(t.Context(), "search", json.RawMessage(`"Paris"`))
	places, _ := found.([]Place)
	if err != nil || len(places) != 1 || places[0].Name != "Paris" {
		t.Fatalf("found %v, %v", found, err)
	}
	for _, c := range [][2]string{{"choose", `{"name":"X","latitude":200}`}, {"choose", `3`}, {"search", `{}`}, {"other", `null`}} {
		if _, err := h.Call(t.Context(), c[0], json.RawMessage(c[1])); err == nil {
			t.Errorf("%v was accepted", c)
		}
	}
	if len(saved) != 0 {
		t.Fatalf("saved %v", saved)
	}
	chosen, _ := json.Marshal(places[0])
	if _, err := h.Call(t.Context(), "choose", chosen); err != nil {
		t.Fatal(err)
	}
	state, _ := h.State().(State)
	if len(saved) != 1 || saved[0].(*Settings).Place.Name != "Paris" || state.Place == nil || state.Place.Name != "Paris" {
		t.Errorf("saved %v, shows %v", saved, state.Place)
	}
}
