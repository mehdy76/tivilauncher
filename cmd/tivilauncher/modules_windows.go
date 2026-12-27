package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"

	"tivilauncher/internal/config"
	"tivilauncher/internal/module"
	"tivilauncher/internal/modules"
)

// running is a module and its service.
type running struct {
	module.Module
	service module.Service
}

func (l *Launcher) newModules() {
	for _, m := range modules.All {
		l.modules = append(l.modules, running{m, m.New(l.host(m.ID, l.log.With("source", m.ID)))})
	}
}

func (l *Launcher) host(id string, log *slog.Logger) module.Host {
	return module.Host{
		Log:     log,
		Changed: l.publish,
		Language: func() string {
			l.mu.Lock()
			defer l.mu.Unlock()
			return l.cfg.UI.Language
		},
		Settings: func() module.Settings {
			l.mu.Lock()
			defer l.mu.Unlock()
			return l.cfg.Modules[id]
		},
		Save: func(settings module.Settings) {
			set := func(c *config.Launcher) error {
				c.SetModule(id, settings)
				return nil
			}
			l.mu.Lock()
			_ = set(&l.cfg)
			_ = l.save(id, set) // shown as not saved
			l.mu.Unlock()
			l.publish()
		},
	}
}

// CallModule does what a screen of a module asks for. Each one has its own methods.
func (l *Launcher) CallModule(ctx context.Context, id, method string, argument json.RawMessage) (any, error) {
	for _, m := range l.modules {
		if m.ID == id {
			return m.service.Call(ctx, method, argument)
		}
	}
	return nil, fmt.Errorf("unknown module %q", id)
}

// moduleStates are for the page, by ID.
func (l *Launcher) moduleStates() map[string]any {
	states := make(map[string]any)
	for _, m := range l.modules {
		states[m.ID] = m.service.State()
	}
	return states
}

// ofModule tells whether a module has this screen.
func (l *Launcher) ofModule(screen string) bool {
	return slices.ContainsFunc(l.modules, func(m running) bool { return m.ID == screen || slices.Contains(m.Screens, screen) })
}
