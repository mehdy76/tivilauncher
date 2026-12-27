package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEditKeepsSites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	none := []string{}
	news := News{Sources: &none, Feeds: []Feed{{Name: "A", URL: "https://a.fr/rss"}}}
	browser := Browser{ShowAds: true, Allowed: []string{"a.fr"}, Search: "qwant", ShowCookies: true}
	site := App{ID: "site-a", Name: "A", Hue: 12, URL: "https://a.fr/", Args: []string{}}
	err := EditLauncher(path, func(l *Launcher) error {
		l.News, l.Browser, l.Apps = news, browser, append(l.Apps, site)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Something else changes later.
	if err := EditLauncher(path, func(l *Launcher) error { l.UI.Language = "en"; return nil }); err != nil {
		t.Fatal(err)
	}
	l, err := LoadLauncher(path)
	if err != nil {
		t.Fatal(err)
	}
	last := l.Apps[len(l.Apps)-1]
	if !reflect.DeepEqual(l.News, news) || !reflect.DeepEqual(l.Browser, browser) || last.ID != site.ID || last.URL != site.URL || last.Hue != site.Hue {
		t.Errorf("read news %+v, browser %+v, site %+v", l.News, l.Browser, last)
	}
}

// Older versions refuse what they do not know.
func TestEditLeavesDefaultsOut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "launcher.json")
	if err := EditLauncher(path, func(*Launcher) error { return nil }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{`"news":`, `"browser":`} {
		if strings.Contains(string(data), name) {
			t.Errorf("%s is written", name)
		}
	}
}
