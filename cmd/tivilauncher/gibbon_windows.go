package main

import (
	"context"
	"time"

	"tivilauncher/internal/config"
	"tivilauncher/internal/fart"
	"tivilauncher/internal/gibbon"
	"tivilauncher/internal/update"
)

// surpriseLook is how soon a change of the setting counts.
const surpriseLook = 10 * time.Second

// surprise is what comes by itself at random moments.
type surprise struct {
	often func(config.Launcher) string
	wait  func(often string) time.Duration // zero for never
	come  func()
}

func (l *Launcher) watchGibbon(ctx context.Context) {
	l.watchSurprise(ctx, surprise{config.Launcher.GibbonOften, gibbon.Wait, l.singGibbon})
}

// watchSurprise makes it come now and then, until ctx ends. Nothing comes with the screen
// off, in front of nobody, and while someone speaks to the TV or listens to a noise.
func (l *Launcher) watchSurprise(ctx context.Context, s surprise) {
	ticker := time.NewTicker(surpriseLook)
	defer ticker.Stop()
	often, next := "", time.Time{}
	for {
		now := time.Now()
		l.mu.Lock()
		wanted, speaking := s.often(l.cfg), l.heard.Status != "" || l.noise.view.Status != ""
		l.mu.Unlock()
		switch {
		case wanted != often:
			often, next = wanted, now.Add(s.wait(wanted))
		case s.wait(often) == 0 || speaking || now.Before(next):
		default:
			unused := min(update.SinceInput(), time.Since(time.Unix(0, l.padAt.Load())))
			if id, _ := l.onScreen(unused); id != "" {
				s.come()
			}
			next = now.Add(s.wait(often))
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
