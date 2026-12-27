package main

import (
	"context"
	"errors"
	"time"

	"tivilauncher/internal/assistant"
	"tivilauncher/internal/config"
	"tivilauncher/internal/weather"
)

// webBrowser is the part of the launcher that opens the browser of the TV.
type webBrowser interface {
	Browse(text string) error // an address, or words to look for
}

// world is what the assistant knows and opens besides what there is to watch.
func (l *Launcher) world(language string) (w assistant.World) {
	w.Forecast = func(ctx context.Context, place string) (weather.Place, *weather.Forecast, error) {
		found, forecast, err := l.weather.Look(ctx, place, language)
		if errors.Is(err, weather.ErrNoPlace) {
			err = assistant.ErrNoPlace
		}
		return found, forecast, err
	}
	if len(l.Snapshot().News.Articles) > 0 {
		w.News = l.headlines
	}
	if browser, ok := any(l).(webBrowser); ok && l.shows(config.ViewBrowser) {
		w.Browse = browser.Browse
	}
	return w
}

// shows tells whether a built-in screen is on the home screen.
func (l *Launcher) shows(view string) bool {
	for _, app := range l.appList() {
		if app.View == view && !app.Hidden {
			return true
		}
	}
	return false
}

func (l *Launcher) headlines() (list []assistant.Headline) {
	for _, a := range l.Snapshot().News.Articles {
		published, _ := time.Parse(time.RFC3339, a.Published)
		list = append(list, assistant.Headline{Title: a.Title, Summary: a.Summary, Source: a.Name, Topic: a.Topic, Published: published})
	}
	return list
}
