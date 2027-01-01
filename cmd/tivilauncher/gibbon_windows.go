package main

import (
	"context"
	"time"

	"tivilauncher/internal/fart"
	"tivilauncher/internal/gibbon"
	"tivilauncher/internal/update"
)

// gibbonLook is how soon a change of the setting counts.
const gibbonLook = 10 * time.Second

// watchGibbon sings now and then, until ctx ends. It keeps quiet with the screen off, in
// front of nobody, and while someone speaks to the TV or listens to a noise.
func (l *Launcher) watchGibbon(ctx context.Context) {
	ticker := time.NewTicker(gibbonLook)
	defer ticker.Stop()
	often, next := "", time.Time{}
	for {
		now := time.Now()
		l.mu.Lock()
		wanted, speaking := l.cfg.GibbonOften(), l.heard.Status != "" || l.noise.view.Status != ""
		l.mu.Unlock()
		switch {
		case wanted != often:
			often, next = wanted, now.Add(gibbon.Wait(wanted))
		case often == gibbon.Off || speaking || now.Before(next):
		default:
			unused := min(update.SinceInput(), time.Since(time.Unix(0, l.padAt.Load())))
			if id, _ := l.onScreen(unused); id != "" {
				l.singGibbon()
			}
			next = now.Add(gibbon.Wait(often))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// singGibbon is as loud as the presses on the remote, or normal when these are silent.
func (l *Launcher) singGibbon() {
	l.mu.Lock()
	often, volume := l.cfg.GibbonOften(), l.cfg.Noise()
	l.mu.Unlock()
	if often == gibbon.Off {
		return
	}
	if volume == fart.Off {
		volume = fart.Normal
	}
	fart.PlayThis(volume, gibbon.Song())
}
