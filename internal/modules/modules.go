// Package modules is the only place of the core that names the modules. The page has
// its own list, in frontend/src/modules/index.ts.
package modules

import (
	"tivilauncher/internal/files"
	"tivilauncher/internal/games"
	"tivilauncher/internal/module"
	"tivilauncher/internal/qbittorrent"
	"tivilauncher/internal/seerr"
	"tivilauncher/internal/tesla"
	"tivilauncher/internal/weather"
)

// All are in the order of the home screen.
var All = []module.Module{weather.Module, qbittorrent.Module, seerr.Module, files.Videos, files.Module, tesla.Module, games.Module}

// IDs are those of all the modules.
func IDs() (ids []string) {
	for _, m := range All {
		ids = append(ids, m.ID)
	}
	return ids
}
