package news

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"tivilauncher/internal/atomicfile"
)

const (
	refreshInterval = 15 * time.Minute
	firstRetry      = time.Minute // doubled up to refreshInterval
	// How often Run looks whether a refresh is due: a sleeping PC and a lost
	// network are noticed that way.
	tick       = 10 * time.Second
	atOnce     = 4  // feeds read at the same time
	perSource  = 6  // articles that a source is sure to show, however old
	fewest     = 2  // of them, when sources are many
	maxShown   = 96 // articles in the state, which every snapshot holds
	maxCache   = 8 << 20
	sameTitle  = 0.85 // of the words in common
	fewestSame = 5    // words, under which titles must be equal
)

// Custom is a feed that the user added.
type Custom struct {
	Name string
	URL  string
	Off  bool
	// Local: it is on the home network, which other feeds may not reach.
	Local bool
}

// ID is the identifier of the feed in the state.
func (c Custom) ID() string {
	sum := sha256.Sum256([]byte(c.URL))
	return "custom-" + hex.EncodeToString(sum[:6])
}

// feedData is what was last read of a feed. Its items are never modified.
type feedData struct {
	URL      string `json:"url"`
	ETag     string `json:"etag,omitempty"`
	Modified string `json:"modified,omitempty"`
	Items    []item `json:"items"`
}

// source is a feed to read, or not.
type source struct {
	Feed
	url   string
	local bool
}

// Service follows the chosen feeds.
type Service struct {
	log     *slog.Logger
	changed func()
	online  func() bool
	file    string // of the cache, "" for none
	client  *http.Client
	now     func() time.Time
	wake    chan struct{}
	tick    time.Duration

	mu       sync.Mutex
	sources  []source
	data     map[string]feedData // by source ID
	articles []Article
	updated  time.Time
	failed   bool // no feed answered the last time
	tried    bool
}

// New returns a service that reads nothing until Choose. It shows at once what
// the file holds. changed is called after State has changed, possibly from
// several goroutines at once; online tells whether there is a network. Both, and
// log, may be nil.
func New(log *slog.Logger, file string, online func() bool, changed func()) *Service {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if changed == nil {
		changed = func() {}
	}
	if online == nil {
		online = func() bool { return true }
	}
	s := &Service{
		log: log, changed: changed, online: online, file: file, client: newClient(), now: time.Now,
		wake: make(chan struct{}, 1), tick: tick, data: map[string]feedData{},
	}
	s.load()
	return s
}

// Choose sets the sources: those of the catalogue by identifier, nil for the
// default ones, and those of the user. It does not wait for the network.
func (s *Service) Choose(chosen *[]string, custom []Custom) {
	var sources []source
	for _, c := range catalogue {
		enabled := c.byDefault
		if chosen != nil {
			enabled = slices.Contains(*chosen, c.ID)
		}
		sources = append(sources, source{Feed: Feed{ID: c.ID, Name: c.Name, Topic: c.Topic, Language: c.Language, Enabled: enabled}, url: c.url})
	}
	for _, c := range custom {
		sources = append(sources, source{Feed: Feed{ID: c.ID(), Name: c.Name, Topic: "custom", Enabled: !c.Off, Custom: true}, url: c.URL, local: c.Local})
	}
	s.mu.Lock()
	missing := false
	for _, src := range sources {
		data, read := s.data[src.ID]
		missing = missing || src.Enabled && (!read || data.URL != src.url)
	}
	s.sources = sources
	s.build()
	s.mu.Unlock()
	if missing {
		s.Refresh()
	}
	s.changed()
}

// DefaultSources are the identifiers chosen when the user did not choose.
func DefaultSources() []string {
	var ids []string
	for _, c := range catalogue {
		if c.byDefault {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// Add reads the feed of an address, that of a site too, and returns it to be
// saved and chosen. The errors are those of this package.
func (s *Service) Add(ctx context.Context, address string) (Custom, error) {
	if s.known(address) {
		return Custom{}, ErrKnown
	}
	f, err := s.discover(ctx, address)
	if err != nil {
		return Custom{}, err
	}
	if s.known(f.source.URL) {
		return Custom{}, ErrKnown
	}
	s.mu.Lock()
	s.data[f.source.ID()] = f.data // shown as soon as chosen
	s.mu.Unlock()
	return f.source, nil
}

// known reports whether an address is that of a source already there.
func (s *Service) known(address string) bool {
	tries := typed(address)
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.sources, func(src source) bool {
		return slices.ContainsFunc(tries, func(u *url.URL) bool { return canonical(u.String()) == canonical(src.url) })
	})
}

// State returns what there is to show. It must not be modified.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := State{Status: StatusReady, Articles: s.articles, Feeds: make([]Feed, len(s.sources))}
	enabled := false
	for i, src := range s.sources {
		state.Feeds[i] = src.Feed
		enabled = enabled || src.Enabled
	}
	if !s.updated.IsZero() {
		state.Updated = s.updated.UTC().Format(time.RFC3339)
	}
	switch {
	case !enabled:
		state.Status = StatusEmpty
	case s.failed:
		state.Status = StatusOffline
	case len(s.articles) == 0 && !s.tried:
		state.Status = StatusLoading
	}
	return state
}

// Refresh asks for the news now.
func (s *Service) Refresh() {
	select {
	case s.wake <- struct{}{}:
	default: // already asked
	}
}

// Run keeps the news up to date until ctx is done. Call it once.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(s.tick)
	defer ticker.Stop()
	var next time.Time // at once
	retry, asked := firstRetry, false
	for ctx.Err() == nil {
		// The clock of the wall: the other one stops while the PC sleeps.
		due := asked || !s.now().Round(0).Before(next)
		switch {
		case !due:
		case !s.online():
			s.setFailed()
		default:
			select {
			case <-s.wake: // this round answers it
			default:
			}
			asked = false
			wait := refreshInterval
			if s.refresh(ctx) {
				retry = firstRetry
			} else {
				wait, retry = retry, min(2*retry, refreshInterval)
			}
			next = s.now().Round(0).Add(wait)
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
			asked = true
		case <-ticker.C:
		}
	}
}

func (s *Service) setFailed() {
	s.mu.Lock()
	changed := !s.failed
	s.failed = true
	s.mu.Unlock()
	if changed {
		s.changed()
	}
}

// refresh reads every chosen feed once, and reports whether one answered. A
// broken feed keeps what it last gave.
func (s *Service) refresh(ctx context.Context) bool {
	s.mu.Lock()
	var chosen []source
	for _, src := range s.sources {
		if src.Enabled {
			chosen = append(chosen, src)
		}
	}
	// With nothing to show, each feed shows as soon as it is there.
	bare := len(s.articles) == 0
	s.mu.Unlock()
	if len(chosen) == 0 {
		return true
	}
	var group sync.WaitGroup
	var answered sync.Map
	slots := make(chan struct{}, atOnce)
	for _, src := range chosen {
		slots <- struct{}{}
		group.Go(func() {
			defer func() { <-slots }()
			if err := s.read(ctx, src); err != nil {
				if ctx.Err() == nil {
					s.log.Warn("a feed was not read", "source", src.Name, "error", err)
				}
				return
			}
			answered.Store(src.ID, true)
			if bare {
				s.mu.Lock()
				s.failed = false
				s.build()
				s.mu.Unlock()
				s.changed()
			}
		})
	}
	group.Wait()
	if ctx.Err() != nil {
		return false
	}
	ok := false
	answered.Range(func(any, any) bool { ok = true; return false })
	s.mu.Lock()
	s.failed, s.tried = !ok, true
	if ok {
		s.updated = s.now()
	}
	s.build()
	s.mu.Unlock()
	if ok {
		s.save()
	}
	s.changed()
	return ok
}

// read asks one feed for what is new.
func (s *Service) read(ctx context.Context, src source) error {
	address, err := url.Parse(src.url)
	if err != nil {
		return errors.New("invalid address")
	}
	local := ""
	if src.local {
		local = address.Hostname()
		ctx = allowHome(ctx, address)
	}
	s.mu.Lock()
	old := s.data[src.ID]
	s.mu.Unlock()
	if old.URL != src.url {
		old = feedData{}
	}
	got, err := get(ctx, s.client, src.url, old.ETag, old.Modified)
	if err != nil || got.body == nil {
		return err
	}
	doc, err := parse(got.body, got.contentType, got.url, local, s.now())
	if err != nil {
		return err
	}
	seen := map[string]time.Time{}
	for _, it := range old.Items {
		seen[it.URL] = it.Seen
	}
	for i := range doc.items {
		if t, known := seen[doc.items[i].URL]; known {
			doc.items[i].Seen = t
		}
	}
	s.mu.Lock()
	s.data[src.ID] = feedData{URL: src.url, ETag: got.etag, Modified: got.modified, Items: doc.items}
	s.mu.Unlock()
	return nil
}

// build makes the list to show of what the chosen feeds gave. s.mu is held.
func (s *Service) build() {
	type entry struct {
		Article
		when  time.Time
		key   string
		words map[string]bool
		minor bool // beyond what its source is sure to show
	}
	enabled := 0
	for _, src := range s.sources {
		if src.Enabled {
			enabled++
		}
	}
	sure := max(fewest, min(perSource, maxShown/max(1, enabled)))
	var all []entry
	for _, src := range s.sources {
		data := s.data[src.ID]
		if !src.Enabled || data.URL != src.url {
			continue
		}
		items := slices.Clone(data.Items)
		slices.SortStableFunc(items, func(a, b item) int { return b.when().Compare(a.when()) })
		for i, it := range items {
			a := Article{ID: it.id(), Title: it.Title, Summary: it.Summary, Source: src.ID, Name: src.Name, Topic: src.Topic, Image: it.Image, URL: it.URL}
			if !it.Published.IsZero() {
				a.Published = it.Published.UTC().Format(time.RFC3339)
			}
			all = append(all, entry{a, it.when(), canonical(it.URL), words(it.Title), i >= sure})
		}
	}
	slices.SortStableFunc(all, func(a, b entry) int { return b.when.Compare(a.when) })
	var kept []entry
	pages := map[string]int{}
next:
	for _, e := range all {
		i, double := pages[e.key]
		for j := 0; !double && j < len(kept); j++ {
			if kept[j].Source != e.Source && similar(kept[j].words, e.words) {
				i, double = j, true
			}
		}
		if double {
			// One gives the other what it lacks.
			if kept[i].Image == "" {
				kept[i].Image = e.Image
			}
			if kept[i].Summary == "" {
				kept[i].Summary = e.Summary
			}
			continue next
		}
		pages[e.key] = len(kept)
		kept = append(kept, e)
	}
	// Every source is sure of its latest; the rest of the room goes to the latest.
	room := maxShown
	for _, e := range kept {
		if !e.minor {
			room--
		}
	}
	articles := []Article{}
	for _, e := range kept {
		if e.minor {
			if room <= 0 {
				continue
			}
			room--
		}
		articles = append(articles, e.Article)
	}
	s.articles = articles
}

var accents = strings.NewReplacer("é", "e", "è", "e", "ê", "e", "ë", "e", "à", "a", "â", "a", "î", "i", "ï", "i", "ô", "o", "ö", "o", "ù", "u", "û", "u", "ü", "u", "ç", "c")

// words are those of a title, without case, accents or punctuation.
func words(title string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.FieldsFunc(accents.Replace(strings.ToLower(title)), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r < 0x370
	}) {
		set[word] = true
	}
	return set
}

// similar reports whether two titles say nearly the same.
func similar(a, b map[string]bool) bool {
	common := 0
	for word := range a {
		if b[word] {
			common++
		}
	}
	union := len(a) + len(b) - common
	if union == common {
		return union > 2
	}
	return common >= fewestSame && float64(common) >= sameTitle*float64(union)
}

// cache is what the file holds.
type cache struct {
	Updated time.Time           `json:"updated,omitzero"`
	Feeds   map[string]feedData `json:"feeds"`
}

func (s *Service) load() {
	if s.file == "" {
		return
	}
	file, err := os.Open(s.file)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.log.Warn("cannot read the last news", "error", err)
		}
		return
	}
	defer file.Close()
	var c cache
	if err := json.NewDecoder(io.LimitReader(file, maxCache)).Decode(&c); err != nil {
		s.log.Warn("cannot read the last news", "error", err)
		return
	}
	if c.Feeds != nil {
		s.data, s.updated = c.Feeds, c.Updated
	}
}

// save keeps the chosen feeds for the next start.
func (s *Service) save() {
	if s.file == "" {
		return
	}
	s.mu.Lock()
	c := cache{Updated: s.updated, Feeds: map[string]feedData{}}
	for _, src := range s.sources {
		if data, ok := s.data[src.ID]; ok && src.Enabled {
			c.Feeds[src.ID] = data
		}
	}
	s.mu.Unlock()
	data, err := json.Marshal(c)
	if err == nil {
		err = atomicfile.Write(s.file, data)
	}
	if err != nil {
		s.log.Warn("cannot keep the news", "error", err)
	}
}
