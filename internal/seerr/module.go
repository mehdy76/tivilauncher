package seerr

import (
	"errors"
	"slices"
	"strings"
	"time"

	"tivilauncher/internal/module"
)

// Module is Seerr, for the core.
var Module = module.Module{
	ID: "seerr", Name: "Seerr", Hue: 275,
	Screens:  []string{"seerrserver"},
	Settings: func() module.Settings { return &Settings{} },
	Orders:   orders,
	// Neither the server nor its key.
	Phone: []string{"browse", "search", "title", "ratings", "requests", "qualities", "request"},
	New:   func(host module.Host) module.Service { return newService(host, nil) },
}

// Settings tell where the server is. Its key is a secret, kept elsewhere.
type Settings struct {
	URL string `json:"url,omitempty"`
}

// Validate implements module.Settings.
func (s *Settings) Validate() error {
	if s.URL != "" && !slices.Equal(addresses(s.URL), []string{s.URL}) {
		return errors.New("url: expected an address such as https://seerr.example.com, with https outside the local network")
	}
	return nil
}

func set(list string) []string { return strings.Fields(list) }

var (
	fillers = set("ouvre ouvrir lance montre affiche voir va vas sur dans a mes les la le l des de du d un une faire fais " +
		"moi nouvelle en cours open show me my the of go to")
	films = set("film films serie series movie movies show shows telechargement telechargements")

	orders = []module.Order{
		// As the voice may write it.
		{Groups: [][]string{set("seerr seer sir overseerr overseer jellyseerr jellyseer")}, Fillers: append(slices.Clone(fillers), films...), Number: none},
		{Groups: [][]string{set("demande demandes request requests"), films}, Fillers: fillers, Number: none}, //nolint:misspell // French
	}
)

func none([]string, time.Time) int { return 0 }
