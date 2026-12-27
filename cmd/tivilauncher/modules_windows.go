package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"tivilauncher/internal/config"
	"tivilauncher/internal/module"
	"tivilauncher/internal/modules"
	"tivilauncher/internal/secret"
	"tivilauncher/internal/stage"
)

// running is a module and its service.
type running struct {
	module.Module
	service module.Service
}

func (l *Launcher) newModules(data string) {
	for _, m := range modules.All {
		l.modules = append(l.modules, running{m, m.New(l.host(m, data))})
	}
}

func (l *Launcher) host(m module.Module, data string) module.Host {
	id := m.ID
	return module.Host{
		Log:     l.log.With("source", id),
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
		Secret: secret.File(filepath.Join(data, module.SecretFile(id))),
		Shown: func() bool {
			l.mu.Lock()
			defer l.mu.Unlock()
			return has(m, l.screen) && l.multi.stage.Layer() == stage.Page || time.Since(l.looked[id]) < lookTime
		},
		AtHome: func() bool {
			l.mu.Lock()
			defer l.mu.Unlock()
			layer := l.multi.stage.Layer()
			return layer == stage.Home || l.screen == screenHome && layer == stage.Page
		},
		Pictures: l.photos,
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
	return slices.ContainsFunc(l.modules, func(m running) bool { return has(m.Module, screen) })
}

func has(m module.Module, screen string) bool {
	return m.ID == screen || slices.Contains(m.Screens, screen)
}
