package files

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"tivilauncher/internal/module"
)

// Videos is a second tile of the explorer, which shows the folders and the videos alone.
// Its page asks Module for everything.
var Videos = module.Module{
	ID: "videos", Name: "Vidéos", Hue: 5,
	Settings: func() module.Settings { return &noSettings{} },
	// Not "la vidéo", which may be the one that plays, nor those of a service that is named.
	Orders: []module.Order{{
		Groups:  [][]string{{"videos"}},
		Fillers: strings.Fields("ouvre ouvrir lance montre affiche voir va vas sur dans mes les l des de du d moi pc ordinateur open show me my the of on go to"),
		Number:  func([]string, time.Time) int { return 0 },
	}},
	New: func(module.Host) module.Service { return videos{} },
}

// noSettings are never written.
type noSettings struct{}

func (*noSettings) Validate() error { return nil }

type videos struct{}

func (videos) Run(ctx context.Context) { <-ctx.Done() }
func (videos) State() any              { return struct{}{} }
func (videos) Tool(string) module.Tool { return module.Tool{} }
func (videos) Call(_ context.Context, method string, _ json.RawMessage) (any, error) {
	return nil, fmt.Errorf("videos: unknown method %q", method)
}
