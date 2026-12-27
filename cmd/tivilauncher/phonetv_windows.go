package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/config"
	"tivilauncher/internal/jellyfin"
	"tivilauncher/internal/source"
	"tivilauncher/internal/stats"
	"tivilauncher/internal/twitch"
	"tivilauncher/internal/youtube"
)

// lookTime is how long a module goes on as if its screen showed, after a phone has
// looked at it. The page asks again well before.
const lookTime = 10 * time.Second

// PhoneView is what a phone shows of the TV. It has no code to sign in with, nor
// anything of the modules that are not made for phones.
type PhoneView struct {
	Apps []AppView `json:"apps"`
	Open []OpenApp `json:"open"`
	// Channel is the last one given to the player of Twitch.
	Channel string `json:"channel"`
	// Beside: a channel can go next to what the player shows.
	Beside   bool                         `json:"beside"`
	Twitch   phoneSource[[]twitch.Stream] `json:"twitch"`
	Jellyfin phoneSource[jellyfin.Items]  `json:"jellyfin"`
	YouTube  phoneSource[youtube.Items]   `json:"youtube"`
	Modules  map[string]any               `json:"modules"`
}

// phoneSource is a service without what signs in.
type phoneSource[T any] struct {
	Status source.Status `json:"status"`
	Items  T             `json:"items"`
}

// PhoneFound is what a search from a phone gives. A service that fails gives nothing.
type PhoneFound struct {
	Twitch   []twitch.FoundChannel `json:"twitch"`
	Jellyfin []jellyfin.Item       `json:"jellyfin"`
	YouTube  []youtube.Video       `json:"youtube"`
}

// PhoneStats is what a phone shows of the PC: nothing of its programs.
type PhoneStats struct {
	Host     string          `json:"host"`
	Uptime   int64           `json:"uptime"` // in seconds
	CPU      *float64        `json:"cpu"`    // load, in percent
	Memory   *stats.Memory   `json:"memory"`
	GPU      *stats.GPU      `json:"gpu"`
	Networks []stats.Network `json:"networks"`
	Disks    []stats.Disk    `json:"disks"`
}

// phoneStats looks at the PC, apart from the panel of the TV: each compares a look
// with its own one before. It releases itself when no phone asks any more.
func (l *Launcher) phoneStats() PhoneStats {
	s := l.phoneLooks.Sample()
	return PhoneStats{s.Host, s.Uptime, s.CPU.Total, s.Memory, s.GPU, s.Networks, s.Disks}
}

// phoneShow is what a phone shows. module is the one it looks at, or "".
func (l *Launcher) phoneShow(module string) any {
	s := l.Snapshot()
	view := PhoneView{
		Apps: s.Apps, Open: s.Stage.Open, Channel: s.Twitch.Player.Channel, Modules: make(map[string]any),
		Twitch:   phoneSource[[]twitch.Stream]{s.Twitch.Status, s.Twitch.Items},
		Jellyfin: phoneSource[jellyfin.Items]{s.Jellyfin.Status, s.Jellyfin.Items},
		YouTube:  phoneSource[youtube.Items]{s.YouTube.Status, s.YouTube.Items},
	}
	items := &view.Jellyfin.Items
	items.Resume, items.Latest, items.Suggested = forPhone(items.Resume), forPhone(items.Latest), forPhone(items.Suggested)
	view.Beside = l.isOpen(playerID) && twitch.HasRoom(filepath.Dir(l.livesFile))
	for _, m := range l.modules {
		if len(m.Phone) == 0 {
			continue
		}
		view.Modules[m.ID] = s.Modules[m.ID]
		if m.ID == module {
			l.mu.Lock()
			l.looked[module] = time.Now()
			l.mu.Unlock()
		}
	}
	return view
}

// forPhone gives the pictures through the PC: the server may be out of reach of the
// phone, and is rarely on HTTPS.
func forPhone(items []jellyfin.Item) []jellyfin.Item {
	items = slices.Clone(items) // shared with the page
	for i := range items {
		if items[i].Image != "" {
			items[i].Image = "picture/" + items[i].ID
		}
	}
	return items
}

// phonePicture is where the picture of something of Jellyfin is, or "".
func (l *Launcher) phonePicture(id string) string {
	item, _ := l.jellyfin.Find(id)
	return item.Image
}

var errNotForPhones = errors.New("not for phones")

// phoneDo is what a phone asks for, besides the buttons of a remote.
func (l *Launcher) phoneDo(ctx context.Context, name string, argument json.RawMessage) (any, error) {
	var a struct {
		ID, Source, Kind, Text, Method, Cursor string
		Beside                                 bool
		Argument                               json.RawMessage
	}
	if err := json.Unmarshal(argument, &a); err != nil {
		return nil, err
	}
	if l.updating() {
		return nil, errBusy
	}
	switch name {
	case "module":
		for _, m := range l.modules {
			if m.ID == a.ID && slices.Contains(m.Phone, a.Method) {
				return m.service.Call(ctx, a.Method, a.Argument)
			}
		}
		return nil, errNotForPhones
	case "stats":
		return l.phoneStats(), nil
	case "search":
		return l.phoneSearch(ctx, a.Text), nil
	case "twitch":
		return l.phoneTwitch(ctx, a.Method, a.ID, a.Text, a.Cursor)
	case "corner":
		return nil, l.PutInCorner(a.ID)
	case "close":
		return nil, l.CloseApp(a.ID)
	case "play", "open", "fill":
		// What the TV was asking or listening to is over.
		l.setMenu(Menu{})
		l.CloseVoice(false)
		l.CancelPending()
	}
	switch name {
	case "fill":
		return nil, l.SwitchTo(a.ID)
	case "open":
		return nil, l.Open(a.ID)
	case "play":
		switch a.Source {
		case config.SourceJellyfin:
			return nil, l.PlayItem(a.ID)
		case config.SourceYouTube:
			return nil, l.PlayVideo(a.ID)
		case config.ViewTwitch:
			return nil, l.play(a.Kind, a.ID, a.Beside && a.Kind == "channel")
		}
	}
	return nil, errNotForPhones
}

// phoneTwitch browses Twitch as the screens of the TV do. Nothing here writes.
func (l *Launcher) phoneTwitch(ctx context.Context, method, id, text, cursor string) (any, error) {
	switch method {
	case "streams": // of a category, or all of them
		return l.TwitchStreams(ctx, id, cursor)
	case "categories":
		return l.TwitchCategories(ctx, cursor)
	case "followed":
		return l.TwitchFollowed(ctx, cursor)
	case "search":
		return l.TwitchSearch(ctx, text)
	case "channel":
		return l.TwitchChannel(ctx, id)
	case "videos":
		return l.TwitchVideos(ctx, id, cursor)
	case "clips":
		return l.TwitchClips(ctx, id, cursor)
	}
	return nil, errNotForPhones
}

// phoneSearch asks every service that is connected, at the same time.
func (l *Launcher) phoneSearch(ctx context.Context, text string) PhoneFound {
	var found PhoneFound
	var searches sync.WaitGroup
	// The failures are logged where they happen.
	if l.twitch.State().Status == source.StatusReady {
		searches.Go(func() {
			answer, _ := l.TwitchSearch(ctx, text)
			found.Twitch = answer.Channels
		})
	}
	if l.jellyfin.State().Status == source.StatusReady {
		searches.Go(func() {
			items, _ := l.SearchJellyfin(ctx, text)
			found.Jellyfin = forPhone(items)
		})
	}
	if l.youtube.State().Status == source.StatusReady {
		searches.Go(func() { found.YouTube, _ = l.SearchYouTube(ctx, text, false) })
	}
	searches.Wait()
	return found
}
