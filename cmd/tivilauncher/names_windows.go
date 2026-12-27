package main

import (
	"context"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/voice"
)

const (
	namesFor     = time.Hour // what a list of names is worth
	namesTimeout = 15 * time.Second
)

// spokenNames are those that no screen has already asked for: the whole library of
// Jellyfin, and the channels followed on Twitch that are not live.
type spokenNames struct {
	mu       sync.Mutex
	asked    time.Time
	followed []string
	titles   []string
}

// refresh asks for the names in the background, for the next sentences.
func (n *spokenNames) refresh(l *Launcher) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if time.Since(n.asked) < namesFor {
		return
	}
	n.asked = time.Now()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), namesTimeout)
		defer cancel()
		// Not signed in, or offline: the names of the screens remain.
		if titles, err := l.jellyfin.Titles(ctx); err == nil {
			n.mu.Lock()
			n.titles = titles
			n.mu.Unlock()
		}
		if page, err := l.twitch.FollowedChannels(ctx, ""); err == nil {
			var names []string
			for _, channel := range page.Items {
				names = append(names, channel.Name)
			}
			n.mu.Lock()
			n.followed = names
			n.mu.Unlock()
		}
	}()
}

// forget is for an account that is gone.
func (n *spokenNames) forget() {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.asked, n.followed, n.titles = time.Time{}, nil, nil
}

// voiceNames are what the user may say now, the most likely first.
func (l *Launcher) voiceNames() voice.Names {
	var n voice.Names
	for _, app := range l.appList() {
		if !app.Hidden {
			n.Apps = append(n.Apps, app.Name)
		}
	}
	l.names.mu.Lock()
	followed, titles := l.names.followed, l.names.titles
	l.names.mu.Unlock()

	// "The second one" is said of the last results, but their names are too.
	for _, name := range l.media.Names() {
		n.Titles = append(n.Titles, name)
	}
	var live, videos []string
	for _, stream := range l.twitch.State().Items {
		live = append(live, stream.Name)
	}
	items := l.youtube.State().Items
	// Those of the latest videos come before the rest, which is sorted by name.
	for _, video := range slices.Concat(items.Recent, items.Earlier) {
		videos = append(videos, video.Channel)
	}
	for _, channel := range items.Channels {
		videos = append(videos, channel.Name)
	}
	n.Channels = unique(mix(slices.Concat(live, followed), videos))
	library := l.jellyfin.State().Items
	for _, item := range slices.Concat(library.Resume, library.Latest) {
		n.Titles = append(n.Titles, item.Title)
	}
	n.Titles = unique(append(n.Titles, titles...))
	return n
}

// mix takes one name of each list in turn.
func mix(a, b []string) (out []string) {
	for i := range max(len(a), len(b)) {
		if i < len(a) {
			out = append(out, a[i])
		}
		if i < len(b) {
			out = append(out, b[i])
		}
	}
	return out
}

func unique(list []string) []string {
	seen := make(map[string]bool, len(list))
	return slices.DeleteFunc(list, func(name string) bool {
		if name == "" || seen[name] {
			return true
		}
		seen[name] = true
		return false
	})
}
