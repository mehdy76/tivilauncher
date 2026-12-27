package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"tivilauncher/internal/module"
)

// Module is the weather, for the core.
var Module = module.Module{
	ID: "weather", Name: "Météo", Hue: 235,
	Screens:  []string{"city"},
	Settings: func() module.Settings { return &Settings{} },
	Orders:   orders,
	New: func(host module.Host) module.Service {
		return hosted{New(host.Log, host.Changed), host}
	},
}

// Settings tell where to forecast. Without a place, nothing is asked to anybody.
type Settings struct {
	Place *Place `json:"place,omitempty"`
}

// Validate implements module.Settings.
func (s *Settings) Validate() error {
	if s.Place != nil && (s.Place.Name == "" || !s.Place.valid()) {
		return errors.New("place: expected a name and coordinates")
	}
	return nil
}

// hosted is the service, in the launcher.
type hosted struct {
	service *Service
	host    module.Host
}

func (h hosted) Run(ctx context.Context) {
	if saved, ok := h.host.Settings().(*Settings); ok {
		if err := h.service.SetPlace(saved.Place); err != nil {
			h.host.Log.Error("no weather", "error", err)
		}
	}
	h.service.Run(ctx)
}

func (h hosted) State() any { return h.service.State() }

func (h hosted) Tool(language string) module.Tool { return NewTool(h.service.Look, language) }

// Call implements module.Service.
func (h hosted) Call(ctx context.Context, method string, argument json.RawMessage) (any, error) {
	switch method {
	case "search": // the towns that a name may mean, the most likely first
		var name string
		if err := json.Unmarshal(argument, &name); err != nil {
			return nil, err
		}
		places, err := h.service.Search(ctx, name, h.host.Language())
		if err != nil {
			h.host.Log.Warn("cannot search a town", "error", err)
		}
		return places, err
	case "choose":
		var place Place
		if err := json.Unmarshal(argument, &place); err != nil {
			return nil, err
		}
		if err := h.service.SetPlace(&place); err != nil {
			return nil, err
		}
		h.host.Save(&Settings{Place: &place})
		return nil, nil
	}
	return nil, fmt.Errorf("weather: unknown method %q", method)
}
