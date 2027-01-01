// Package tesla shows the battery of a Tesla car, and sets its climate and its heated
// seats, through the Fleet API of Tesla. It can neither unlock the car nor start it, and
// never asks where it is. A paired phone can do all that the TV can, the setup included.
package tesla

import (
	"strings"
	"time"

	"tivilauncher/internal/module"
)

// Module is the car, for the core.
var Module = module.Module{
	ID: "tesla", Name: "Tesla", Hue: 20,
	Screens:  []string{"teslasetup"},
	Settings: func() module.Settings { return &Settings{} },
	Orders: []module.Order{{
		Groups: [][]string{strings.Fields("tesla voiture car")},
		Fillers: strings.Fields("ouvre ouvrir montre affiche voir va vas sur dans a ma mon la le l de du d etat batterie " +
			"clim climatisation moi open show me my the of go to battery climate"),
		Number: func([]string, time.Time) int { return 0 },
	}},
	Phone: []string{"refresh", "command", "set", "publickey", "signinhere", "code", "cancel", "choose", "forget"},
	New:   func(host module.Host) module.Service { return newService(host) },
}

// Settings are empty: all that the module keeps is in its secret.
type Settings struct{}

// Validate implements module.Settings.
func (*Settings) Validate() error { return nil }
