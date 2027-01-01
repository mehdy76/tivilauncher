package main

import (
	"context"
	"path/filepath"
	"time"

	"tivilauncher/internal/screentime"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/stats"
	"tivilauncher/internal/update"
)

const (
	screenLook = 2 * time.Second
	// screenGap is more than a late look: the PC slept meanwhile.
	screenGap  = 10 * time.Second
	screenSave = time.Minute
	// homeUnused is how long the page counts without anything pressed. Nothing plays
	// there: nobody looks at it any more.
	homeUnused = 5 * time.Minute

	launcherID = "tivilauncher" // the page itself, next to the applications
)

// StatsView is what the panel of the statistics shows.
type StatsView struct {
	stats.Sample
	Screen screentime.View `json:"screen"`
}

func (l *Launcher) newScreenTime(data string) {
	log, err := screentime.Open(filepath.Join(data, "screentime.json"), time.Now)
	if err != nil {
		l.log.Error("the screen time starts from zero", "error", err)
	}
	l.screenTime = log
}

// watchScreen counts how long each application shows, until ctx ends.
func (l *Launcher) watchScreen(ctx context.Context) {
	ticker := time.NewTicker(screenLook)
	defer ticker.Stop()
	looked, saved := time.Now(), time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		// The clock that time.Since reads may stop while the PC sleeps, or not.
		spent := time.Since(looked)
		looked = time.Now()
		if spent > screenGap {
			continue
		}
		unused := min(update.SinceInput(), time.Since(time.Unix(0, l.padAt.Load())))
		if id, name := l.onScreen(unused); id != "" {
			l.screenTime.Add(id, name, spent)
		}
		if time.Since(saved) >= screenSave {
			saved = time.Now()
			l.saveScreenTime()
		}
	}
}

func (l *Launcher) saveScreenTime() {
	if err := l.screenTime.Save(); err != nil {
		l.log.Warn("cannot save the screen time", "error", err)
	}
}

// onScreen tells what the user looks at, one thing at a time for the sum to be that of
// the screen: the main application even under a menu, else the small picture, else the
// page. It is empty when nothing shows, or when the page was not used for a while.
func (l *Launcher) onScreen(unused time.Duration) (id, name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := &l.multi.stage
	shows := s.Corner()
	if s.Layer() != stage.Page && s.Main() != "" {
		shows = s.Main()
	}
	switch {
	case l.menu.Black:
		return "", ""
	case shows != "":
		app := l.tile(shows)
		return app.ID, app.Name
	case unused > homeUnused:
		return "", ""
	}
	if l.screen != screenHome {
		for _, app := range l.cfg.Apps {
			if app.View == l.screen {
				return app.ID, app.Name
			}
		}
	}
	return launcherID, "TiviLauncher"
}
