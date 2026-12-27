package weather

import (
	"context"
	"errors"
	"strings"
)

// ErrNoPlace is why Look gives nothing: no town of that name, or none chosen.
var ErrNoPlace = errors.New("weather: no such place")

// Look returns the forecast of a town, once, without following it. That of the
// place already followed costs no request.
func (s *Service) Look(ctx context.Context, name, language string) (Place, *Forecast, error) {
	state := s.State()
	if name == "" && state.Place == nil {
		return Place{}, nil, ErrNoPlace
	}
	if state.Place != nil && (name == "" || strings.EqualFold(name, state.Place.Name)) {
		if state.Forecast != nil {
			return *state.Place, state.Forecast, nil
		}
		forecast, _, err := s.client.forecast(ctx, *state.Place)
		return *state.Place, forecast, err
	}
	places, err := s.client.search(ctx, name, language)
	if err != nil {
		return Place{}, nil, err
	}
	if len(places) == 0 {
		return Place{}, nil, ErrNoPlace
	}
	forecast, _, err := s.client.forecast(ctx, places[0])
	return places[0], forecast, err
}
