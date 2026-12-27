package qbittorrent

import (
	"context"
	"encoding/json"
	"fmt"

	"tivilauncher/internal/module"
)

// ID names the module, and so the file of its account.
const ID = "qbittorrent"

// Module is qBittorrent, for the core.
var Module = module.Module{
	ID: ID, Name: "qBittorrent", Hue: 260,
	Screens:  []string{"qbittorrent-setup"},
	Settings: func() module.Settings { return &Settings{} },
	Orders:   orders,
	Phone:    []string{"pause", "resume"},
	New: func(host module.Host) module.Service {
		s := New(host.Log, host.Secret, host.Changed, host.Shown)
		s.atHome = host.AtHome
		return hosted{s, host}
	},
}

// Settings tell where the server is. The user and the password are in the secret.
type Settings struct {
	URL string `json:"url,omitempty"`
}

// Validate implements module.Settings.
func (s *Settings) Validate() error {
	if s.URL == "" {
		return nil
	}
	if address, err := Address(s.URL); err != nil {
		return fmt.Errorf("url: %w", err)
	} else if address != s.URL {
		return fmt.Errorf("url: expected %q", address)
	}
	return nil
}

// hosted is the service, in the launcher.
type hosted struct {
	service *Service
	host    module.Host
}

func (h hosted) Run(ctx context.Context) {
	if saved, ok := h.host.Settings().(*Settings); ok && saved.URL != "" {
		h.service.SetURL(saved.URL)
	}
	h.service.Run(ctx)
}

func (h hosted) State() any { return h.service.State() }

func (h hosted) Tool(language string) module.Tool { return NewTool(h.service.State, language) }

// Call implements module.Service.
func (h hosted) Call(ctx context.Context, method string, argument json.RawMessage) (any, error) {
	switch method {
	case "refresh":
		h.service.Refresh()
		return nil, nil
	case "connect": // answers why it cannot, or ""
		var l Login
		if err := json.Unmarshal(argument, &l); err != nil {
			return nil, err
		}
		return h.service.Connect(ctx, l, func(address string) error {
			h.host.Save(&Settings{URL: address}) // the page tells when it fails
			return nil
		}), nil
	case "forget":
		err := h.service.Forget()
		h.host.Save(&Settings{})
		return nil, err
	case "pause", "resume":
		var id string
		if err := json.Unmarshal(argument, &id); err != nil {
			return nil, err
		}
		err := h.service.Pause(ctx, id, method == "pause")
		if err != nil {
			h.host.Log.Warn("torrent not changed", "method", method, "error", err)
		}
		return nil, err
	}
	return nil, fmt.Errorf("qbittorrent: unknown method %q", method)
}
