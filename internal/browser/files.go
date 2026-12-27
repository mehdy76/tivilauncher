package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"tivilauncher/internal/atomicfile"
	"tivilauncher/internal/signal"
)

// Two programs share the favourites and the last pages. Each writes one file and only
// reads that of the other, so nothing is ever lost between them.
const (
	keptFile  = "browser.json"       // of the launcher
	pagesFile = "browser-pages.json" // of the browser
)

const (
	maxSites  = 60
	maxRecent = 12
	maxName   = 80
	maxOrders = 50
	// MaxImage is how long the icon of a site may be, as a data: address.
	MaxImage   = 48 << 10
	imageStart = "data:image/png;base64,"
	maxFile    = 8 << 20
)

// Kept is what the launcher keeps, and the browser reads.
type Kept struct {
	Sites []Site `json:"sites"`
	// Forgotten are the pages removed from the last ones, and when.
	Forgotten map[string]time.Time `json:"forgotten,omitempty"`
	// Handled is the last order of the browser carried out.
	Handled int64 `json:"handled"`
	// ShowAds and Allowed copy the settings, for the browser.
	ShowAds bool     `json:"showAds"`
	Allowed []string `json:"allowed,omitempty"`
	// ShowCookies copies the setting about the banners.
	ShowCookies bool `json:"showCookies,omitempty"`
}

// Page is one that was seen.
type Page struct {
	URL   string    `json:"url"`
	Name  string    `json:"name"`
	Image string    `json:"image,omitempty"`
	At    time.Time `json:"at"`
}

// What the browser asks the launcher.
const (
	Keep   = "keep"
	Forget = "forget"
	Pin    = "pin"
	Unpin  = "unpin"
	Allow  = "allow" // the advertisements of a site
	Block  = "block"
)

// Order is something that the user asked in the browser and that the launcher does.
type Order struct {
	Number int64  `json:"number"` // grows
	Do     string `json:"do"`
	URL    string `json:"url"`
	Name   string `json:"name,omitempty"`
	Image  string `json:"image,omitempty"`
}

// Pages is what the browser keeps, and the launcher reads.
type Pages struct {
	Recent []Page `json:"recent"`
	// Zoom of a site, in percent of the usual one.
	Zoom map[string]int `json:"zoom,omitempty"`
	// Pointer are the sites used with a pointer rather than a focus.
	Pointer []string `json:"pointer,omitempty"`
	Orders  []Order  `json:"orders,omitempty"`
}

func load(path string, into any) error {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size() > maxFile {
		return errors.New("too large a file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, into)
}

func save(path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data)
}

// LoadKept reads the file of the launcher. What is wrong in it is left out.
func LoadKept(dataDir string) (k Kept, err error) {
	if err = load(filepath.Join(dataDir, keptFile), &k); err != nil {
		return Kept{}, err
	}
	k.Sites = slices.DeleteFunc(k.Sites, func(s Site) bool { return !ValidSite(s.URL) })
	for i := range k.Sites {
		k.Sites[i].Name, k.Sites[i].Image = Name(k.Sites[i].Name, k.Sites[i].URL), Image(k.Sites[i].Image)
	}
	return k, nil
}

// Save writes the file of the launcher.
func (k Kept) Save(dataDir string) error { return save(filepath.Join(dataDir, keptFile), k) }

// LoadPages reads the file of the browser. What is wrong in it is left out: names and
// addresses come from the web.
func LoadPages(dataDir string) (p Pages, err error) {
	if err = load(filepath.Join(dataDir, pagesFile), &p); err != nil {
		return Pages{}, err
	}
	p.Recent = slices.DeleteFunc(p.Recent, func(page Page) bool { return !ValidSite(page.URL) })
	p.Recent = p.Recent[:min(len(p.Recent), maxRecent)]
	for i := range p.Recent {
		p.Recent[i].Name, p.Recent[i].Image = Name(p.Recent[i].Name, p.Recent[i].URL), Image(p.Recent[i].Image)
	}
	return p, nil
}

// Save writes the file of the browser.
func (p Pages) Save(dataDir string) error { return save(filepath.Join(dataDir, pagesFile), p) }

// Name makes one that can be shown out of the title of a page.
func Name(title, address string) string {
	title = strings.Join(strings.FieldsFunc(title, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }), " ")
	if title == "" {
		return Host(address)
	}
	if letters := []rune(title); len(letters) > maxName {
		title = strings.TrimSpace(string(letters[:maxName-1])) + "…"
	}
	return title
}

// Image returns an icon that is safe to show, or "".
func Image(data string) string {
	encoded, found := strings.CutPrefix(data, imageStart)
	if !found || len(data) > MaxImage {
		return ""
	}
	if _, err := base64.StdEncoding.DecodeString(encoded); err != nil {
		return ""
	}
	return data
}

// See puts a page first among the last ones.
func (p *Pages) See(page Page) {
	page.Name = Name(page.Name, page.URL)
	p.Recent = slices.DeleteFunc(p.Recent, func(old Page) bool { return old.URL == page.URL })
	p.Recent = slices.Insert(p.Recent, 0, page)
	p.Recent = p.Recent[:min(len(p.Recent), maxRecent)]
}

// Ask adds an order. The launcher does it at once if it runs, else when it starts.
func (p *Pages) Ask(o Order, handled int64) {
	o.Number = time.Now().UnixNano()
	p.Orders = slices.DeleteFunc(p.Orders, func(old Order) bool { return old.Number <= handled })
	if n := len(p.Orders); n > 0 {
		o.Number = max(o.Number, p.Orders[n-1].Number+1)
	}
	p.Orders = append(p.Orders, o)
	p.Orders = p.Orders[max(0, len(p.Orders)-maxOrders):]
}

// Shown returns the last pages, without the favourites and those forgotten since.
func (k Kept) Shown(recent []Page) []Site {
	sites := []Site{}
	for _, page := range recent {
		at, forgotten := k.Forgotten[page.URL]
		if k.find(page.URL) < 0 && (!forgotten || page.At.After(at)) {
			sites = append(sites, Site{URL: page.URL, Name: page.Name, Image: page.Image})
		}
	}
	return sites
}

func (k Kept) find(address string) int {
	return slices.IndexFunc(k.Sites, func(s Site) bool { return Same(s.URL, address) })
}

// Find returns a favourite.
func (k Kept) Find(address string) (Site, bool) {
	if i := k.find(address); i >= 0 {
		return k.Sites[i], true
	}
	return Site{}, false
}

// Put adds a favourite at the end, or changes the one that has this address. An empty
// name or image keeps the present one.
func (k *Kept) Put(s Site) error {
	if !ValidSite(s.URL) {
		return errors.New("not the address of a site")
	}
	s.Image = Image(s.Image)
	i := k.find(s.URL)
	if i < 0 {
		if len(k.Sites) >= maxSites {
			return errors.New("too many favourites")
		}
		s.Name = Name(s.Name, s.URL)
		k.Sites = append(slices.Clone(k.Sites), s) // others may be reading it
		return nil
	}
	next := k.Sites[i]
	if strings.TrimSpace(s.Name) != "" {
		next.Name = Name(s.Name, s.URL)
	}
	if s.Image != "" {
		next.Image = s.Image
	}
	k.Sites = slices.Clone(k.Sites)
	k.Sites[i] = next
	return nil
}

// Drop removes a favourite, and a page from the last ones.
func (k *Kept) Drop(address string, recent []Page) {
	if i := k.find(address); i >= 0 {
		k.Sites = slices.Delete(slices.Clone(k.Sites), i, i+1)
	}
	forgotten := make(map[string]time.Time)
	for _, page := range recent { // the others do not show any more
		if at, found := k.Forgotten[page.URL]; found {
			forgotten[page.URL] = at
		}
		if Same(page.URL, address) {
			forgotten[page.URL] = time.Now()
		}
	}
	k.Forgotten = forgotten
}

// Same tells whether two addresses are those of one page.
func Same(a, b string) bool { return trimmed(a) == trimmed(b) }

func trimmed(address string) string {
	address, _, _ = strings.Cut(address, "#")
	address = strings.TrimPrefix(strings.TrimPrefix(address, "https://"), "http://")
	return strings.TrimSuffix(strings.TrimPrefix(address, "www."), "/")
}

// changedEvent is how the browser tells that its file changed.
const changedEvent = `Local\TiviLauncherBrowser`

// TellChanged is for the browser. It fails when no launcher listens.
func TellChanged() error { return signal.Send(changedEvent) }

// OnChanged calls changed each time the browser tells, until ctx ends.
func OnChanged(ctx context.Context, changed func()) error {
	return signal.Listen(ctx, changedEvent, changed)
}
