package main

import (
	"log/slog"
	"slices"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/news"
)

func TestNewsSourcesAreSaved(t *testing.T) {
	at := testPaths(t)
	cfg := config.DefaultLauncher()
	cfg.News.Feeds = []config.Feed{{Name: "Chez moi", URL: "https://example.com/rss"}}
	if err := config.EditLauncher(at.config, func(c *config.Launcher) error { c.News = cfg.News; return nil }); err != nil {
		t.Fatal(err)
	}
	l := newLauncher(cfg, false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	l.chooseNews()
	saved := func() config.News {
		t.Helper()
		c, err := config.LoadLauncher(at.config)
		if err != nil {
			t.Fatal(err)
		}
		return c.News
	}
	first := news.DefaultSources()[0]
	custom := news.Custom{URL: "https://example.com/rss"}.ID()

	if err := l.SetFeed(first, false); err != nil {
		t.Fatal(err)
	}
	if got := saved().Sources; got == nil || slices.Contains(*got, first) || len(*got) != len(news.DefaultSources())-1 {
		t.Errorf("sources: %v", got)
	}
	for _, id := range news.DefaultSources() {
		_ = l.SetFeed(id, false)
	}
	if got := saved().Sources; got == nil || len(*got) != 0 {
		t.Errorf("none must stay none: %v", got)
	}
	if err := l.SetFeed(custom, false); err != nil || !saved().Feeds[0].Off {
		t.Errorf("custom: %v %+v", err, saved().Feeds)
	}
	if l.Snapshot().News.Status != news.StatusEmpty {
		t.Error("no source is left")
	}
	if l.SetFeed("nothing", true) == nil {
		t.Error("an unknown source was accepted")
	}
	l.RemoveFeed(custom)
	if got := saved().Feeds; len(got) != 0 || len(l.Snapshot().News.Feeds) == 0 {
		t.Errorf("feeds: %+v", got)
	}
	if got := l.AddFeed("not an address"); got != feedInvalid {
		t.Error(got)
	}
}
