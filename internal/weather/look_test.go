package weather

import (
	"errors"
	"net/http"
	"testing"
)

func TestLook(t *testing.T) {
	asked := 0
	s, _ := start(t, func(w http.ResponseWriter, r *http.Request) {
		asked++
		switch r.URL.Query().Get("name") {
		case "":
			_, _ = w.Write([]byte(answer))
		case "Marseille":
			_, _ = w.Write([]byte(`{"results":[{"name":"Marseille","latitude":43.3,"longitude":5.4},{"name":"Marseille","latitude":1,"longitude":1}]}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	if _, _, err := s.Look(t.Context(), "", "fr"); !errors.Is(err, ErrNoPlace) || asked != 0 {
		t.Errorf("without a place: %v, asked %d times", err, asked)
	}
	place, forecast, err := s.Look(t.Context(), "Marseille", "fr")
	if err != nil || place.Latitude != 43.3 || len(forecast.Daily) != 2 || s.State().Place != nil {
		t.Errorf("%+v, %+v, %v", place, forecast, err)
	}
	if _, _, err := s.Look(t.Context(), "Nowhere", "fr"); !errors.Is(err, ErrNoPlace) {
		t.Error(err)
	}
}
