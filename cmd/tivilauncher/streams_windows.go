package main

import (
	"path/filepath"
	"slices"

	"tivilauncher/internal/twitch"
)

// OpenStream is a channel that the player shows.
type OpenStream struct {
	Login string `json:"login"`
	Name  string `json:"name"`
	// Thumbnail is a recent picture, when the launcher knows one.
	Thumbnail string `json:"thumbnail,omitempty"`
}

// How the list of the open applications shows the streams that play.
const (
	cardsEach = "each"
	cardsOne  = "one"
)

func streamCards(grouped bool) string {
	if grouped {
		return cardsOne
	}
	return cardsEach
}

// streamsChanged reads which channels the player shows.
func (l *Launcher) streamsChanged() {
	streams := twitch.Playing(filepath.Dir(l.livesFile))
	l.mu.Lock()
	changed := !slices.Equal(l.multi.streams, streams)
	l.multi.streams = streams
	l.mu.Unlock()
	if changed {
		l.publish()
	}
}

// streamIndex returns the place of a channel in the player, 0 for the main one, which
// also stands for one that has gone.
func (l *Launcher) streamIndex(login string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return max(0, slices.Index(l.multi.streams, login))
}

// nameStreams must not hold l.mu, which Twitch may be waiting for.
func (l *Launcher) nameStreams(open []OpenApp) {
	for _, app := range open {
		if len(app.Streams) == 0 {
			continue
		}
		known := append(twitch.Lives(l.twitch.State().Items), twitch.Others(filepath.Dir(l.livesFile))...)
		for i := range app.Streams {
			s := &app.Streams[i]
			if at := slices.IndexFunc(known, func(live twitch.Live) bool { return live.Login == s.Login }); at >= 0 {
				s.Name, s.Thumbnail = known[at].Name, known[at].Thumbnail
			}
		}
	}
}

// Stream acts on one of the channels that the player shows: "full" fills the screen
// with it while the others go on behind, "together" shares it between all, "manage" shows the panel of the streams on
// it, "corner" makes it the small picture, and "close" closes only that one.
func (l *Launcher) Stream(login, do string) error {
	l.mu.Lock()
	index, count := slices.Index(l.multi.streams, login), len(l.multi.streams)
	l.mu.Unlock()
	if index < 0 || !l.isOpen(playerID) {
		return errNotOpen
	}
	channel := "--channel=" + login
	switch do {
	case "full", "together", "manage":
		return l.bring(playerID, channel, "--do="+do)
	case "corner":
		if index > 0 {
			if err := l.apps.Tell(playerID, channel); err != nil {
				return err
			}
		}
		return l.PutInCorner(playerID)
	case "close":
		if count == 1 {
			return l.CloseApp(playerID)
		}
		return l.apps.Tell(playerID, channel, "--do=close")
	}
	return errUnknownAction
}
