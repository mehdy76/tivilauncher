package main

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/browser"
	"tivilauncher/internal/config"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/voice"
)

func webLauncher(t *testing.T) (*Launcher, paths) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	return l, at
}

func TestPinnedSite(t *testing.T) {
	l, at := webLauncher(t)
	const address = "https://www.arte.tv/fr/"
	if err := l.KeepSite(address, "Arte"); err != nil {
		t.Fatal(err)
	}
	if err := l.PinSite(address, true); err != nil {
		t.Fatal(err)
	}
	if err := l.PinSite(address, true); err != nil { // once is enough
		t.Fatal(err)
	}
	s := l.Snapshot()
	last := s.Apps[len(s.Apps)-1]
	if last.ID != "site-arte-tv" || last.Name != "Arte" || last.Hue != browser.Hue(address) || len(s.Apps) != len(config.DefaultLauncher().Apps)+1 {
		t.Errorf("apps = %+v", s.Apps)
	}
	if len(s.Browser.Sites) != 1 || !s.Browser.Sites[0].Pinned || !s.Settings.Apps[len(s.Settings.Apps)-1].Installed {
		t.Errorf("browser = %+v", s.Browser)
	}
	if err := l.KeepSite(address, "Arte TV"); err != nil {
		t.Fatal(err)
	}
	if kept, _ := browser.LoadKept(at.data); len(kept.Sites) != 1 || !kept.Sites[0].Pinned {
		t.Errorf("the browser does not know: %+v", kept)
	}
	saved, err := config.LoadLauncher(at.config)
	if i := pinnedAt(saved.Apps, address); err != nil || i < 0 || saved.Apps[i].Name != "Arte TV" {
		t.Fatalf("saved %+v, %v", saved.Apps, err)
	}
	again := newLauncher(saved, false, at, slog.New(slog.DiscardHandler))
	if state := again.Snapshot().Browser; len(state.Sites) != 1 || state.Sites[0].Name != "Arte TV" || !state.Sites[0].Pinned {
		t.Errorf("after a restart: %+v", state)
	}
	if err := l.ForgetSite(address); err != nil {
		t.Fatal(err)
	}
	if s := l.Snapshot(); len(s.Browser.Sites) != 0 || len(s.Apps) != len(config.DefaultLauncher().Apps) {
		t.Errorf("not forgotten: %+v", s.Browser)
	}
}

func TestSiteRefused(t *testing.T) {
	l, _ := webLauncher(t)
	for _, address := range []string{"", "file:///C:/Windows", "javascript:alert(1)", "http://localhost:8443/", "https://me:secret@example.com/", "--url"} {
		if l.OpenSite(address) == nil || l.KeepSite(address, "x") == nil || l.PinSite(address, true) == nil {
			t.Errorf("accepted %q", address)
		}
	}
	if l.Browse("  ") == nil || l.Open(browserID) == nil {
		t.Error("opened nothing")
	}
}

func TestLastAppStays(t *testing.T) {
	l, _ := webLauncher(t)
	const address = "https://example.com/"
	if err := l.PinSite(address, true); err != nil {
		t.Fatal(err)
	}
	for _, app := range config.DefaultLauncher().Apps {
		if err := l.SetAppHidden(app.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	if l.PinSite(address, false) == nil || l.ForgetSite(address) == nil || len(l.Snapshot().Apps) != 1 {
		t.Error("the home screen is empty")
	}
}

func TestSiteID(t *testing.T) {
	list := []config.App{{ID: "site-example-com"}, {ID: "site-example-com-2"}}
	for address, want := range map[string]string{
		"https://example.com/a":                          "site-example-com-3",
		"https://www.a.fr/":                              "site-a-fr",
		"https://日本.jp/":                                 "site-jp",
		"https://" + strings.Repeat("long.", 12) + "fr/": "site-long-long-long-long-lo",
	} {
		if got := siteID(address, list); got != want {
			t.Errorf("%s: %q, not %q", address, got, want)
		}
	}
}

func TestOrdersOfTheBrowser(t *testing.T) {
	l, at := webLauncher(t)
	const address = "https://example.com/"
	pages := browser.Pages{Recent: []browser.Page{{URL: "https://other.org/", Name: "Other", At: time.Now()}}}
	for _, o := range []browser.Order{
		{Do: browser.Pin, URL: address, Name: "Example"},
		{Do: browser.Pin, URL: "http://127.0.0.1/", Name: "Here"},
		{Do: browser.Allow, URL: address},
		{Do: "format", URL: address},
	} {
		pages.Ask(o, 0)
	}
	if err := pages.Save(at.data); err != nil {
		t.Fatal(err)
	}
	l.obeyBrowser()
	s := l.Snapshot().Browser
	if len(s.Sites) != 1 || !s.Sites[0].Pinned || len(s.Recent) != 1 || s.Recent[0].Name != "Other" {
		t.Errorf("state = %+v", s)
	}
	kept, err := browser.LoadKept(at.data)
	if err != nil || kept.Handled != pages.Orders[3].Number || !slices.Equal(kept.Allowed, []string{"example.com"}) {
		t.Errorf("kept = %+v, %v", kept, err)
	}
	// Not twice.
	if err := l.ForgetSite(address); err != nil {
		t.Fatal(err)
	}
	if l.obeyBrowser(); len(l.Snapshot().Browser.Sites) != 0 {
		t.Error("an old order was carried out again")
	}
}

func TestBrowserSettings(t *testing.T) {
	l, at := webLauncher(t)
	if err := l.SetOption("ads", "false"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetOption("search", "qwant"); err != nil {
		t.Fatal(err)
	}
	kept, _ := browser.LoadKept(at.data)
	if s := l.Snapshot().Browser; s.Blocker || s.Search != "qwant" || !kept.ShowAds {
		t.Errorf("browser = %+v, kept %+v", s, kept)
	}
}

func TestCookieBanners(t *testing.T) {
	l, at := webLauncher(t)
	if got := l.Snapshot().Browser.Cookies; got != "" {
		t.Errorf("%q without the extension", got)
	}
	folder := filepath.Join(at.programs, "extensions", "cookies")
	if err := errors.Join(os.MkdirAll(folder, 0o755), os.WriteFile(filepath.Join(folder, "manifest.json"), []byte("{}"), 0o644)); err != nil {
		t.Fatal(err)
	}
	l.newBrowser(at.data, at.programs)
	if got := l.Snapshot().Browser.Cookies; got != "hidden" {
		t.Errorf("%q by default", got)
	}
	for _, value := range []string{"shown", "hidden"} {
		if err := l.SetOption("cookies", value); err != nil {
			t.Fatal(err)
		}
		kept, err := browser.LoadKept(at.data)
		if got := l.Snapshot().Browser.Cookies; err != nil || got != value || kept.ShowCookies != (value == "shown") {
			t.Errorf("%q: %q, kept %+v, %v", value, got, kept, err)
		}
	}
	data, err := os.ReadFile(at.config)
	if err != nil || strings.Contains(string(data), "showCookies") {
		t.Errorf("older versions refuse %s, %v", data, err)
	}
}

func TestTileOfTheBrowser(t *testing.T) {
	l, _ := webLauncher(t)
	if err := l.PinSite("https://www.arte.tv/", true); err != nil {
		t.Fatal(err)
	}
	l.arrange(func(s *stage.Stage) { s.Full(browserID) })
	for site, want := range map[string]string{"https://arte.tv/x": "site-arte-tv", "https://example.com/": "browser"} {
		l.mu.Lock()
		l.web.site = site
		l.mu.Unlock()
		if got := l.Snapshot().Stage.Open[0]; got.App != want || got.ID != browserID {
			t.Errorf("%s: %+v", site, got)
		}
	}
}

func TestFavouriteByVoice(t *testing.T) {
	l, _ := webLauncher(t)
	const address = "https://www.allocine.fr/"
	if err := l.KeepSite(address, "AlloCiné : Cinéma, séries et vidéos"); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]voice.Intent{
		"Ouvre Allociné.":                     {Kind: voice.Site, Text: address},
		"va sur arte.tv":                      {Kind: voice.Site, Text: "https://www.arte.tv/fr/"},
		"cherche sur Internet la tarte Tatin": {Kind: voice.Browse, Text: "tarte Tatin"},
		"quelles sont les infos":              {Kind: voice.News},
		"affiche les statistiques":            {Kind: voice.Stats},
		"ouvre Découvrir":                     {Kind: voice.Discover},
	} {
		if got := l.understand(text); got != want {
			t.Errorf("%q gave %+v", text, got)
		}
		if want.Kind == voice.Site && !browser.ValidSite(want.Text) {
			t.Errorf("the browser refuses %q", want.Text)
		}
	}
}
