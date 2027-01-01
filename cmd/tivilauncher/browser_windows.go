package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tivilauncher/internal/browser"
	"tivilauncher/internal/config"
	"tivilauncher/internal/stage"
)

// browserID is an application that the home screen does not list: every site opens in
// it. It is a program of its own, because Wails exposes the Launcher service to every
// window of this one.
const browserID = "web-browser"

// web is what the launcher knows of the browser. Its fields change under Launcher.mu.
type web struct {
	data  string // folder of the files
	kept  browser.Kept
	pages browser.Pages
	site  string // in the browser now
	// cookies: an extension can hide the banners about cookies.
	cookies bool
}

func (l *Launcher) newBrowser(data, programs string) {
	l.web.data, l.web.cookies = data, browser.CookieExtension(programs) != ""
	kept, err := browser.LoadKept(data)
	if err != nil {
		l.log.Error("the favourites are lost", "error", err)
	}
	l.web.kept = kept
	l.readPages()
	l.keepWeb()
}

// readPages follows the file of the browser. It needs l.mu, once the launcher runs.
func (l *Launcher) readPages() {
	pages, err := browser.LoadPages(l.web.data)
	if err != nil {
		l.log.Warn("cannot read the last pages", "error", err)
		return
	}
	l.web.pages = pages
}

// keepWeb saves the favourites, with the settings that the browser needs. It needs
// l.mu, once the launcher runs.
func (l *Launcher) keepWeb() {
	l.web.kept.Sites = l.sites()
	l.web.kept.ShowAds, l.web.kept.Allowed = l.cfg.Browser.ShowAds, l.cfg.Browser.Allowed
	l.web.kept.ShowCookies = l.cfg.Browser.ShowCookies
	if err := l.web.kept.Save(l.web.data); err != nil {
		l.log.Error("cannot save the favourites", "error", err)
	}
}

// browserState is what the page shows. It needs l.mu.
func (l *Launcher) browserState() browser.State {
	return browser.State{Sites: l.sites(), Recent: l.web.kept.Shown(l.web.pages.Recent), Blocker: !l.cfg.Browser.ShowAds, Search: l.engine(), Cookies: l.cookies()}
}

// cookies is what becomes of the banners. It needs l.mu.
func (l *Launcher) cookies() string {
	switch {
	case !l.web.cookies:
		return ""
	case l.cfg.Browser.ShowCookies:
		return "shown"
	}
	return "hidden"
}

// sites are the favourites. Those on the home screen are the ones of the settings.
func (l *Launcher) sites() []browser.Site {
	sites := slices.Clone(l.web.kept.Sites)
	for i := range sites {
		at := pinnedAt(l.cfg.Apps, sites[i].URL)
		sites[i].Pinned = at >= 0 && !l.cfg.Apps[at].Hidden
	}
	return sites
}

func (l *Launcher) engine() string {
	if slices.Contains(browser.Engines, l.cfg.Browser.Search) {
		return l.cfg.Browser.Search
	}
	return browser.DefaultEngine
}

func pinnedAt(list []config.App, address string) int {
	return slices.IndexFunc(list, func(a config.App) bool { return a.URL != "" && browser.Same(a.URL, address) })
}

// siteTile is the application of the home screen that stands for the browser: the
// pinned site that it shows, or its own. It needs l.mu.
func (l *Launcher) siteTile() int {
	host := browser.Host(l.web.site)
	i := slices.IndexFunc(l.cfg.Apps, func(a config.App) bool { return a.URL != "" && !a.Hidden && browser.Host(a.URL) == host })
	if i < 0 {
		i = slices.IndexFunc(l.cfg.Apps, func(a config.App) bool { return a.View == config.ViewBrowser })
	}
	return i
}

// OpenSite shows a page of the web in the browser of the TV. One that is open goes there
// by itself.
func (l *Launcher) OpenSite(address string) error {
	if !browser.ValidSite(address) {
		return errors.New("not the address of a site")
	}
	if l.updating() {
		return errors.New("an update is being installed")
	}
	l.mu.Lock()
	l.web.site = address
	ui, engine := l.cfg.UI, l.engine()
	l.mu.Unlock()
	l.hush()
	if l.isOpen(browserID) && l.apps.Window(browserID) != 0 {
		return l.bring(browserID, "--url="+address)
	}
	l.closed(browserID)
	return l.apps.Open(browserID, "--url="+address, "--language="+ui.Language, "--theme="+ui.Theme, "--highlight="+ui.Highlight, "--scale="+strconv.Itoa(ui.Scale), "--keyboard="+ui.Keyboard, "--search="+engine)
}

// closed forgets a program of ours that has no window any more, for it to start again.
func (l *Launcher) closed(id string) {
	l.apps.Close(id)  // it may be closing
	if l.isOpen(id) { // appClosed may come too late
		l.arrange(func(s *stage.Stage) {
			if s.Main() == id {
				s.Keep() // for no other application to take its place
			}
			s.Closed(id)
		})
	}
}

// Browse opens what the user typed or said: the address of a site, or a search.
func (l *Launcher) Browse(text string) error {
	l.mu.Lock()
	engine := l.engine()
	l.mu.Unlock()
	address := browser.Address(text, engine)
	if address == "" {
		return errors.New("nothing to open")
	}
	return l.OpenSite(address)
}

// KeepSite adds a favourite, or gives another name to one.
func (l *Launcher) KeepSite(address, name string) error {
	return l.changeSites(func() error { return l.keepSite(browser.Site{URL: address, Name: name}) })
}

// ForgetSite removes a favourite, or one of the last pages.
func (l *Launcher) ForgetSite(address string) error {
	return l.changeSites(func() error { return l.forgetSite(address) })
}

// PinSite puts a site on the home screen like an application, or removes it from there.
func (l *Launcher) PinSite(address string, pinned bool) error {
	return l.changeSites(func() error {
		if pinned {
			return l.pinSite(browser.Site{URL: address})
		}
		return l.unpinSite(address)
	})
}

func (l *Launcher) changeSites(change func() error) error {
	l.mu.Lock()
	err := change()
	if err == nil {
		l.keepWeb()
	}
	l.mu.Unlock()
	if err != nil {
		l.log.Warn("the favourites did not change", "error", err)
		return err
	}
	l.publish()
	return nil
}

// The methods below need l.mu.

func (l *Launcher) keepSite(s browser.Site) error {
	if s.Name == "" || s.Image == "" { // what the page said of itself
		for _, page := range l.web.pages.Recent {
			if browser.Same(page.URL, s.URL) {
				s.Name, s.Image = first(s.Name, page.Name), first(s.Image, page.Image)
			}
		}
	}
	known, was := l.web.kept.Find(s.URL)
	if err := l.web.kept.Put(s); err != nil {
		return err
	}
	now, _ := l.web.kept.Find(s.URL)
	if was && known.Name != now.Name {
		return l.changePinned(func(list []config.App) ([]config.App, error) {
			if i := pinnedAt(list, s.URL); i >= 0 {
				list[i].Name = now.Name
			}
			return list, nil
		})
	}
	return nil
}

func (l *Launcher) forgetSite(address string) error {
	if err := l.unpinSite(address); err != nil {
		return err
	}
	l.web.kept.Drop(address, l.web.pages.Recent)
	return nil
}

func (l *Launcher) pinSite(s browser.Site) error {
	if err := l.keepSite(s); err != nil {
		return err
	}
	site, _ := l.web.kept.Find(s.URL)
	return l.changePinned(func(list []config.App) ([]config.App, error) {
		if i := pinnedAt(list, site.URL); i >= 0 {
			list[i].Hidden = false
			return list, nil
		}
		return append(list, config.App{ID: siteID(site.URL, list), Name: site.Name, URL: site.URL, Hue: browser.Hue(site.URL)}), nil
	})
}

func (l *Launcher) unpinSite(address string) error {
	return l.changePinned(func(list []config.App) ([]config.App, error) {
		i := pinnedAt(list, address)
		if i < 0 {
			return list, nil
		}
		if config.BuiltInSite(list[i]) {
			list[i].Hidden = true
		} else {
			list = slices.Delete(list, i, i+1)
		}
		if !slices.ContainsFunc(list, func(a config.App) bool { return !a.Hidden && !l.absent(a) }) {
			return nil, errors.New("at least one application must show")
		}
		return list, nil
	})
}

// changePinned changes the applications now, and for the next times if it can be saved.
func (l *Launcher) changePinned(change func([]config.App) ([]config.App, error)) error {
	next, err := change(slices.Clone(l.cfg.Apps)) // others may be reading it
	if err != nil || slices.EqualFunc(next, l.cfg.Apps, sameApp) {
		return err
	}
	l.cfg.Apps = next
	_ = l.save("apps", func(c *config.Launcher) error { // shown as not saved
		list, err := change(slices.Clone(c.Apps))
		if err == nil {
			c.Apps = list
		}
		return err
	})
	return nil
}

// sameApp compares what the changes above touch.
func sameApp(a, b config.App) bool { return a.ID == b.ID && a.Name == b.Name && a.Hidden == b.Hidden }

func first(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var notInID = regexp.MustCompile(`[^a-z0-9]+`)

// siteID makes the identifier of a pinned site, that no other application has.
func siteID(address string, list []config.App) string {
	name := strings.Trim(notInID.ReplaceAllString(browser.Host(address), "-"), "-")
	id := strings.TrimRight("site-"+name[:min(len(name), 22)], "-")
	taken := func(id string) bool {
		return slices.ContainsFunc(list, func(a config.App) bool { return a.ID == id })
	}
	for n := 2; ; n++ {
		if !taken(id) {
			return id
		}
		if next := fmt.Sprintf("%s-%d", id, n); !taken(next) {
			return next
		}
	}
}

// followBrowser does what the user asks in the browser, until ctx ends.
func (l *Launcher) followBrowser(ctx context.Context) {
	l.obeyBrowser() // what was asked while the launcher was not there
	if err := browser.OnChanged(ctx, l.obeyBrowser); err != nil {
		l.log.Warn("the browser cannot ask for anything", "error", err)
	}
}

// obeyBrowser reads the file of the browser. The browser only writes there what the user
// chose in its menu, but the names and the addresses are those of the pages: each order is
// checked like those of our own page.
func (l *Launcher) obeyBrowser() {
	l.mu.Lock()
	l.readPages()
	if recent := l.web.pages.Recent; len(recent) > 0 && l.multi.stage.Has(browserID) {
		l.web.site = recent[0].URL
	}
	done := false
	for _, o := range l.web.pages.Orders {
		if o.Number <= l.web.kept.Handled {
			continue
		}
		l.web.kept.Handled, done = o.Number, true
		if err := l.obey(o); err != nil {
			l.log.Warn("the browser asked for something impossible", "order", o.Do, "error", err)
		}
	}
	if done {
		l.keepWeb()
	}
	l.mu.Unlock()
	l.publish()
}

func (l *Launcher) obey(o browser.Order) error {
	if !browser.ValidSite(o.URL) {
		return errors.New("not the address of a site")
	}
	site := browser.Site{URL: o.URL, Name: o.Name, Image: o.Image}
	switch o.Do {
	case browser.Keep:
		return l.keepSite(site)
	case browser.Forget:
		return l.forgetSite(o.URL)
	case browser.Pin:
		return l.pinSite(site)
	case browser.Unpin:
		return l.unpinSite(o.URL)
	case browser.Allow, browser.Block:
		l.allowAds(browser.Host(o.URL), o.Do == browser.Allow)
		return nil
	}
	return errors.New("unknown order")
}

// allowAds turns the blocker off or on for a site.
func (l *Launcher) allowAds(host string, allowed bool) {
	set := func(c *config.Launcher) error {
		hosts := slices.DeleteFunc(slices.Clone(c.Browser.Allowed), func(h string) bool { return h == host })
		if allowed {
			hosts = append(hosts, host)
		}
		c.Browser.Allowed = hosts
		return nil
	}
	_ = set(&l.cfg)
	_ = l.save("allowed", set) // shown as not saved
}

// siteImages are the icons of the pinned sites, by address. It needs l.mu.
func (l *Launcher) siteImages() map[string]string {
	images := make(map[string]string)
	for _, app := range l.cfg.Apps {
		if app.URL == "" {
			continue
		}
		if site, found := l.web.kept.Find(app.URL); found {
			images[app.ID] = site.Image
		}
	}
	return images
}

// openTile opens an application that the browser shows, if it is one.
func (l *Launcher) openTile(app config.App) (opened bool, err error) {
	switch {
	case app.URL != "":
		l.mu.Lock()
		i := l.siteTile()
		shown := l.multi.stage.Has(browserID) && i >= 0 && l.cfg.Apps[i].ID == app.ID
		l.mu.Unlock()
		if shown { // back to the page that was being read
			return true, l.SwitchTo(browserID)
		}
		return true, l.OpenSite(app.URL)
	case app.View == config.ViewBrowser && l.isOpen(browserID):
		return true, l.SwitchTo(browserID)
	}
	return false, nil
}
