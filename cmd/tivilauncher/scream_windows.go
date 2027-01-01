package main

import (
	"context"

	"tivilauncher/internal/config"
	"tivilauncher/internal/fart"
	"tivilauncher/internal/scream"
)

func (l *Launcher) watchScream(ctx context.Context) {
	l.watchSurprise(ctx, surprise{config.Launcher.ScreamOften, scream.Wait, l.scream})
}

// scream is as loud as we can, whatever the noise of the remote is: that is the point. It
// returns once the monster is gone.
func (l *Launcher) scream() {
	l.mu.Lock()
	often := l.cfg.ScreamOften()
	l.mu.Unlock()
	if often == scream.Off {
		return
	}
	if err := scream.Show(func(shriek []byte) { fart.PlayThis(fart.Loud, shriek) }); err != nil {
		l.log.Warn("the monster cannot show", "error", err)
	}
}
