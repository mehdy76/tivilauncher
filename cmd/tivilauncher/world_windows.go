package main

import (
	"time"

	"tivilauncher/internal/assistant"
	"tivilauncher/internal/config"
	"tivilauncher/internal/voice"
)

// world is what the assistant knows and opens besides what there is to watch.
func (l *Launcher) world(language string) (w assistant.World) {
	for _, m := range l.modules {
		if tool := m.service.Tool(language); tool.Name != "" {
			w.Modules = append(w.Modules, tool)
		}
	}
	if len(l.Snapshot().News.Articles) > 0 {
		w.News = l.headlines
	}
	w.Noise = l.noiseTool()
	if l.shows(config.ViewBrowser) {
		w.Browse = l.browseByName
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

// browseByName opens a favourite, another site, or a search.
func (l *Launcher) browseByName(text string) error {
	if address, ok := voice.FavouriteNamed(text, l.favourites()); ok {
		return l.OpenSite(address)
	}
	return l.Browse(text)
}
