package main

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"tivilauncher/internal/config"
	"tivilauncher/internal/netstate"
	"tivilauncher/internal/news"
)

const (
	newsFile   = "news.json" // the last articles, in the data folder
	addTimeout = 30 * time.Second
)

// Answers of AddFeed.
const (
	feedAdded       = ""
	feedInvalid     = "invalid"
	feedUnreachable = "unreachable"
	feedNone        = "none"
	feedKnown       = "known"
)

func (l *Launcher) newNews(data string) {
	l.news = news.New(l.log.With("source", "news"), filepath.Join(data, newsFile), netstate.Online, l.publish)
}

// runNews needs emit, unlike what newLauncher does.
func (l *Launcher) runNews(ctx context.Context) {
	l.chooseNews()
	l.news.Run(ctx)
}

// chooseNews gives the service the sources of the settings.
func (l *Launcher) chooseNews() {
	l.mu.Lock()
	chosen := l.cfg.News
	l.mu.Unlock()
	custom := make([]news.Custom, len(chosen.Feeds))
	for i, f := range chosen.Feeds {
		custom[i] = news.Custom(f)
	}
	l.news.Choose(chosen.Sources, custom)
}

// RefreshNews reads the sources again, now.
func (l *Launcher) RefreshNews() { l.news.Refresh() }

// SetFeed switches a source on or off.
func (l *Launcher) SetFeed(id string, enabled bool) error {
	feeds := l.news.State().Feeds
	i := slices.IndexFunc(feeds, func(f news.Feed) bool { return f.ID == id })
	if i < 0 {
		return errors.New("unknown source")
	}
	custom := feeds[i].Custom
	l.changeNews(func(n *config.News) {
		if custom {
			for i := range n.Feeds {
				if news.Custom(n.Feeds[i]).ID() == id {
					n.Feeds[i].Off = !enabled
				}
			}
			return
		}
		sources := news.DefaultSources()
		if n.Sources != nil {
			sources = slices.Clone(*n.Sources)
		}
		sources = slices.DeleteFunc(sources, func(s string) bool { return s == id })
		if enabled {
			sources = append(sources, id)
		}
		if sources == nil {
			sources = []string{} // none, rather than those by default
		}
		n.Sources = &sources
	})
	return nil
}

// AddFeed adds the feed of an address, which may be that of a site.
func (l *Launcher) AddFeed(address string) string {
	ctx, cancel := context.WithTimeout(context.Background(), addTimeout)
	defer cancel()
	added, err := l.news.Add(ctx, address)
	switch {
	case errors.Is(err, news.ErrInvalid):
		return feedInvalid
	case errors.Is(err, news.ErrNone):
		return feedNone
	case errors.Is(err, news.ErrKnown):
		return feedKnown
	case err != nil:
		return feedUnreachable
	}
	l.changeNews(func(n *config.News) {
		if !slices.ContainsFunc(n.Feeds, func(f config.Feed) bool { return f.URL == added.URL }) {
			n.Feeds = append(n.Feeds, config.Feed(added))
		}
	})
	return feedAdded
}

// RemoveFeed forgets a source that the user added.
func (l *Launcher) RemoveFeed(id string) {
	l.changeNews(func(n *config.News) {
		n.Feeds = slices.DeleteFunc(n.Feeds, func(f config.Feed) bool { return news.Custom(f).ID() == id })
	})
}

// changeNews changes the sources now, and for the next times if it can be saved.
func (l *Launcher) changeNews(change func(*config.News)) {
	l.mu.Lock()
	l.cfg.News.Feeds = slices.Clone(l.cfg.News.Feeds) // others may be reading it
	change(&l.cfg.News)
	_ = l.save("news", func(c *config.Launcher) error { // shown as not saved
		change(&c.News)
		return nil
	})
	l.mu.Unlock()
	l.chooseNews()
}
