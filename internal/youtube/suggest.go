package youtube

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"tivilauncher/internal/plain"
	"tivilauncher/internal/source"
)

const (
	popularTime   = 2 * time.Hour // each list costs a unit, and moves slowly
	ownCategories = 2             // popular lists asked besides the general one
	maxLaunched   = 30
	perChannelAt  = 2 // suggested at once
	longWord      = 5 // letters: shorter ones say nothing about a subject
	defaultRegion = "FR"
)

// launch is what is remembered of a video started here.
type launch struct {
	Video    string `json:"video"`
	Title    string `json:"title"`
	Channel  string `json:"channel"` // its ID
	Category string `json:"category"`
}

// history remembers the latest launches, encrypted, on this PC only.
type history struct {
	mu     sync.Mutex
	store  source.Store // nil to keep them in memory
	latest []launch     // the last one first
}

func (h *history) open(store source.Store) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.store = store
	data, err := store.Load()
	if err != nil || data == nil {
		return err
	}
	return json.Unmarshal(data, &h.latest)
}

func (h *history) add(v Video) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	rest := slices.DeleteFunc(slices.Clone(h.latest), func(l launch) bool { return l.Video == v.ID })
	h.latest = append([]launch{{v.ID, v.Title, v.channelID, v.category}}, rest...)
	h.latest = h.latest[:min(len(h.latest), maxLaunched)]
	if h.store == nil {
		return nil
	}
	data, err := json.Marshal(h.latest)
	if err != nil {
		return err
	}
	return h.store.Save(data)
}

func (h *history) list() []launch {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.latest // never modified, only replaced
}

func (h *history) forget() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.latest = nil
	if h.store == nil {
		return nil
	}
	return h.store.Delete()
}

// popular returns what a region watches now, from the most watched. YouTube has no
// list for some categories.
func popular(ctx context.Context, get getter, region, category string) ([]Video, error) {
	query := url.Values{
		"part": {"snippet,contentDetails"}, "chart": {"mostPopular"}, "regionCode": {region}, "maxResults": {strconv.Itoa(pageSize)},
	}
	if category != "" {
		query.Set("videoCategoryId", category)
	}
	var page videoPage
	if err := get(ctx, "/videos", query, &page); err != nil {
		return nil, err
	}
	return page.videos(shortest), nil
}

// favourites returns the categories of the subscriptions, the main ones first, and
// the share of each.
func favourites(videos []Video, launched []launch) ([]string, map[string]float64) {
	share := map[string]float64{}
	total := 0.0
	count := func(category string, weight float64) {
		if category != "" {
			share[category] += weight
			total += weight
		}
	}
	for _, v := range videos {
		count(v.category, 1)
	}
	for _, l := range launched {
		count(l.Category, 3) // really watched, rather than only published
	}
	for category := range share {
		share[category] /= total
	}
	names := slices.SortedFunc(maps.Keys(share), func(a, b string) int {
		return cmp.Or(cmp.Compare(share[b], share[a]), cmp.Compare(a, b))
	})
	return names, share
}

// taste is what the ranking knows about the user.
type taste struct {
	share    map[string]float64 // of each category
	followed map[string]bool    // channels
	launched []launch
	hidden   map[string]bool // videos of the other rows
}

// suggest ranks videos by hand, since YouTube gives its recommendations to no
// program. Each one gets points for
//   - its category, by its share in what the user follows and starts (up to 3);
//   - its channel, when followed (1) or started lately (1 for each time, up to 2);
//   - the long words that its title shares with what was started (up to 1);
//   - its rank among the popular ones (up to 1) and its age (1 when new, half after
//     three days).
//
// The best one is then taken again and again, losing a point for each video of the
// same channel already taken and a little for its category. Channels that are
// followed get half of the row at most: they have rows of their own.
func suggest(pool []Video, t taste, now time.Time) []Video {
	started, words := map[string]float64{}, map[string]bool{}
	done := map[string]bool{}
	maps.Copy(done, t.hidden)
	for _, l := range t.launched {
		done[l.Video] = true
		if l.Channel != "" {
			started[l.Channel]++
		}
		for _, word := range plain.Words(l.Title) {
			words[word] = len(word) >= longWord
		}
	}
	type candidate struct {
		video Video
		score float64
	}
	var all []candidate
	for i, v := range pool {
		if done[v.ID] {
			continue
		}
		done[v.ID] = true // the lists overlap
		score := 3*t.share[v.category] + min(started[v.channelID], 2)
		if t.followed[v.channelID] {
			score++
		}
		shared := 0.0
		for _, word := range plain.Words(v.Title) {
			if words[word] {
				shared += 0.5
			}
		}
		score += min(shared, 1) + 1 - float64(i)/float64(len(pool))
		score += 1 / (1 + max(0, now.Sub(v.Published).Hours()/72))
		all = append(all, candidate{v, score})
	}
	row := []Video{}
	channels, categories, followed := map[string]int{}, map[string]int{}, 0
	for len(row) < rowLength {
		best, top := -1, 0.0
		for i, c := range all {
			known := t.followed[c.video.channelID]
			if channels[c.video.channelID] >= perChannelAt || (known && followed >= rowLength/2) {
				continue
			}
			score := c.score - float64(channels[c.video.channelID]) - 0.15*float64(categories[c.video.category])
			if best < 0 || score > top {
				best, top = i, score
			}
		}
		if best < 0 {
			break
		}
		v := all[best].video
		all = slices.Delete(all, best, best+1)
		row = append(row, v)
		channels[v.channelID]++
		categories[v.category]++
		if t.followed[v.channelID] {
			followed++
		}
	}
	return row
}

// suggested completes the rows. It never fails: without the popular lists, there
// are still the videos of the subscriptions that found no room.
func (p *provider) suggested(ctx context.Context, get getter, items Items, all []Video, now time.Time) []Video {
	launched := p.history.list()
	names, share := favourites(all, launched)
	if !now.Before(p.popularUntil) {
		var pool []Video
		for _, category := range append([]string{""}, names[:min(len(names), ownCategories)]...) {
			if list, err := popular(ctx, get, cmp.Or(p.region, defaultRegion), category); err == nil {
				pool = append(pool, list...)
			}
		}
		if ctx.Err() == nil {
			p.popularUntil = now.Add(popularTime)
		}
		if len(pool) > 0 {
			p.popular = pool
		}
	}
	t := taste{share: share, launched: launched, followed: map[string]bool{}, hidden: map[string]bool{}}
	for _, channel := range items.Channels {
		t.followed[channel.ID] = true
	}
	for _, v := range slices.Concat(items.Recent, items.Earlier) {
		t.hidden[v.ID] = true
	}
	return suggest(slices.Concat(p.popular, all), t, now)
}

// Personalize gives what the suggestions need, before Run: the country whose popular
// videos are looked at, as two letters, and where to remember what is started.
func (s *Service) Personalize(region string, store source.Store) error {
	if s.provider == nil {
		return nil
	}
	s.provider.region = region
	return s.provider.history.open(store)
}

// Played remembers a video that was started, for the next suggestions.
func (s *Service) Played(v Video) error {
	if s.provider == nil {
		return nil
	}
	return s.provider.history.add(v)
}

// SignOut forgets the account, and what was started with it.
func (s *Service) SignOut() {
	if s.provider != nil {
		if err := s.provider.history.forget(); err != nil {
			s.provider.log.Error("cannot delete what was started", "error", err)
		}
	}
	s.Service.SignOut()
}
