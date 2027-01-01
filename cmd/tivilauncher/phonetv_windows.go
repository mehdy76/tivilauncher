package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/config"
	"tivilauncher/internal/jellyfin"
	"tivilauncher/internal/module"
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
	// Channel is the main one of the player of Twitch, or else the last one given to it.
	Channel string `json:"channel"`
	// Beside: a channel can go next to what the player shows.
	Beside   bool                         `json:"beside"`
	Twitch   phoneSource[[]twitch.Stream] `json:"twitch"`
	Jellyfin phoneSource[jellyfin.Items]  `json:"jellyfin"`
	YouTube  phoneSource[youtube.Items]   `json:"youtube"`
	Modules  map[string]any               `json:"modules"`
	// Video is the file of the PC that plays, or null.
	Video *PhoneVideo `json:"video"`
	// Theme is the one that the page of the TV shows now.
	Theme   string `json:"theme"`
	Sleep   int    `json:"sleep"`   // minutes left of the sleep timer, 0 without one
	Warning bool   `json:"warning"` // it is its last minute
	Radio   string `json:"radio"`   // name of the station that plays, or ""
	Place   string `json:"place"`   // corner of the small picture
	Undo    bool   `json:"undo"`    // the last one put there can be taken back
	Games   bool   `json:"games"`   // the TV shows them: this phone can be a pad
}

// ShownTheme is told by the page: only it knows when the evening theme takes over.
func (l *Launcher) ShownTheme(theme string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.shownTheme = theme
}

// theme is what the TV shows, or what was chosen until its page has said.
func (l *Launcher) theme(chosen string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return cmp.Or(l.shownTheme, chosen)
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

// phoneShow is what a phone shows. looked is the module it looks at, or "".
func (l *Launcher) phoneShow(looked string) any {
	s := l.Snapshot()
	view := PhoneView{
		Theme: l.theme(s.UI.Theme),
		Apps:  s.Apps, Open: s.Stage.Open, Channel: s.Twitch.Player.Channel, Modules: make(map[string]any),
		Twitch:   phoneSource[[]twitch.Stream]{s.Twitch.Status, s.Twitch.Items},
		Jellyfin: phoneSource[jellyfin.Items]{s.Jellyfin.Status, s.Jellyfin.Items},
		YouTube:  phoneSource[youtube.Items]{s.YouTube.Status, s.YouTube.Items},
		Sleep:    s.Sleep.Minutes, Warning: s.Sleep.Warning, Place: string(s.Stage.Place), Undo: s.Stage.Undo != nil, Games: l.gameShown(),
	}
	for _, station := range s.Radio.Stations {
		if station.ID == s.Radio.Playing {
			view.Radio = station.Name
		}
	}
	if s.Video != nil {
		playing := phoneVideo(s.Video.Playing, time.Now())
		view.Video = &playing
	}
	for _, app := range s.Stage.Open {
		if len(app.Streams) > 0 {
			view.Channel = app.Streams[0].Login // the user may have gone to another one
		}
	}
	items := &view.Jellyfin.Items
	items.Resume, items.Latest, items.Suggested = forPhone(items.Resume), forPhone(items.Latest), forPhone(items.Suggested)
	view.Beside = l.isOpen(playerID) && twitch.HasRoom(filepath.Dir(l.livesFile))
	for _, m := range l.modules {
		if len(m.Phone) == 0 {
			continue
		}
		view.Modules[m.ID] = s.Modules[m.ID]
		if m.ID == looked {
			l.mu.Lock()
			l.looked[looked] = time.Now()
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
		ID, Source, Kind, Text, Method, Cursor, Path string
		Beside                                       bool
		Argument                                     json.RawMessage
	}
	if err := json.Unmarshal(argument, &a); err != nil {
		return nil, err
	}
	if l.updating() {
		return nil, errBusy
	}
	if answer, ours, err := l.phoneControl(ctx, name, argument); ours {
		return answer, err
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
	case "video":
		order, err := videoOrder(argument)
		if err != nil {
			return nil, err
		}
		return nil, l.Video(string(order.Do), order.Value)
	case "watch":
		return l.phoneWatch(ctx, a.ID, a.Path)
	case "corner":
		return nil, l.PutInCorner(a.ID)
	case "reduce":
		return nil, l.Reduce(a.ID)
	case "close":
		return nil, l.CloseApp(a.ID)
	case "stream":
		if a.Method == "close" {
			return nil, l.Stream(a.ID, a.Method)
		}
	}
	switch name {
	case "play", "open", "fill", "stream":
		l.makeWay()
	}
	switch name {
	case "fill":
		return nil, l.SwitchTo(a.ID)
	case "stream":
		return nil, l.Stream(a.ID, a.Method)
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

// makeWay ends what the TV was asking or listening to.
func (l *Launcher) makeWay() {
	l.setMenu(Menu{})
	l.CloseVoice(false)
	l.CancelPending()
	l.CancelVideoEngine()
}

// Why a phone waits for the TV, besides the refusals of the module.
const watchEngine = "engine"

// PhoneWatch is what became of a file that a phone asked to play on the TV.
type PhoneWatch struct {
	Status string `json:"status"` // "ready", or why it does not play
}

// phoneWatch plays a file that a module lets the phones see. The first time, the TV
// asks before mpv is downloaded: a phone cannot answer.
func (l *Launcher) phoneWatch(ctx context.Context, id, path string) (any, error) {
	for _, m := range l.modules {
		watcher, ok := m.service.(module.Watcher)
		if m.ID != id || !ok || len(m.Phone) == 0 {
			continue
		}
		refusal, err := watcher.Watchable(ctx, path)
		if err != nil {
			return nil, err
		}
		if refusal != "" {
			return PhoneWatch{refusal}, nil
		}
		l.setMenu(Menu{})
		l.CloseVoice(false)
		l.CancelPending()
		if err := l.PlayFile(path, false); err != nil {
			return nil, err
		}
		l.mu.Lock()
		waits := l.videos.engine.Status != ""
		l.mu.Unlock()
		if waits {
			return PhoneWatch{watchEngine}, nil
		}
		return PhoneWatch{"ready"}, nil
	}
	return nil, errNotForPhones
}

// phoneTwitch browses Twitch as the screens of the TV do. Writing in a chat is apart:
// see phoneSay.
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
