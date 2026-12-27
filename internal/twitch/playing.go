package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	"tivilauncher/internal/atomicfile"
)

// The player may show any channel, but LivesFile only holds the followed ones. It
// says in PlayingFile which channels play, a list of logins, the main one first, and the
// launcher answers in OthersFile, a list of Live like the other one. Two files apart
// leave LivesFile as it was, for a player or a launcher of another version.
const (
	PlayingFile = "twitch-playing.json"
	OthersFile  = "twitch-others.json"
)

const (
	playingPoll = 2 * time.Second // how soon a channel that starts is noticed
	maxPlaying  = 4               // what the player shows at once
)

// playing is what FollowPlaying remembers from one look to the next.
type playing struct {
	asked   []string // at the last request
	next    time.Time
	known   []Live
	written []byte
}

// FollowPlaying keeps OthersFile, in dir, up to date while open says that the player
// runs: the channels on its screen are asked about as they start, then every
// minute. It works until ctx ends.
func (s *Service) FollowPlaying(ctx context.Context, dir string, open func() bool) {
	tick := time.NewTicker(playingPoll)
	defer tick.Stop()
	var p playing
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if !open() {
			p = playing{}
			continue
		}
		s.lookAtPlaying(ctx, dir, &p)
	}
}

func (s *Service) lookAtPlaying(ctx context.Context, dir string, p *playing) {
	logins := s.unfollowed(filepath.Join(dir, PlayingFile))
	fresh := slices.ContainsFunc(logins, func(login string) bool { return !slices.Contains(p.asked, login) })
	if len(logins) > 0 && (fresh || !time.Now().Before(p.next)) {
		p.asked, p.next = logins, time.Now().Add(refreshInterval)
		// What fails stays as it was: the service says by itself what is wrong.
		if streams, err := s.streamsOf(ctx, logins); err == nil {
			p.known = Lives(streams)
		}
	}
	others := []Live{}
	for _, live := range p.known {
		if slices.Contains(logins, live.Login) {
			others = append(others, live)
		}
	}
	data, err := json.Marshal(others)
	if err != nil || bytes.Equal(data, p.written) {
		return
	}
	if atomicfile.Write(filepath.Join(dir, OthersFile), data) == nil {
		p.written = data // else tried again at the next look
	}
}

// shownIn returns the channels that PlayingFile, at path, tells about.
func shownIn(path string) (logins []string, err error) {
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &logins)
	}
	return logins, err
}

// Playing returns the channels that the player shows, the main one first, given the
// folder of PlayingFile. None is a video, a clip, or a player that does not tell.
func Playing(dir string) []string {
	logins, err := shownIn(filepath.Join(dir, PlayingFile))
	if err != nil {
		return nil
	}
	logins = slices.DeleteFunc(logins, func(login string) bool { return !ValidLogin(login) })
	return logins[:min(len(logins), maxPlaying)]
}

// Others returns what OthersFile, in dir, tells.
func Others(dir string) (others []Live) {
	if data, err := os.ReadFile(filepath.Join(dir, OthersFile)); err == nil {
		_ = json.Unmarshal(data, &others) // only names are missing without it
	}
	return others
}

// HasRoom reports whether a channel can go next to what the player shows, given the
// folder of PlayingFile: not next to a video or a clip, which leave the list empty, nor
// to as many channels as it can show.
func HasRoom(dir string) bool {
	logins, err := shownIn(filepath.Join(dir, PlayingFile))
	// A player that does not tell checks by itself.
	return err != nil || len(logins) > 0 && len(logins) < maxPlaying
}

// unfollowed returns the channels of PlayingFile that State does not tell about:
// none without an account, for nothing to be asked.
func (s *Service) unfollowed(path string) []string {
	if _, signedIn := s.Account(); !signedIn {
		return nil
	}
	shown, err := shownIn(path)
	if err != nil {
		return nil
	}
	followed := s.State().Items
	shown = slices.DeleteFunc(shown, func(login string) bool {
		return !ValidLogin(login) || slices.ContainsFunc(followed, func(f Stream) bool { return f.Login == login })
	})
	return shown[:min(len(shown), maxPlaying)]
}

// streamsOf returns those of these channels that are live.
func (s *Service) streamsOf(ctx context.Context, logins []string) (streams []Stream, err error) {
	err = s.ask(ctx, func(ctx context.Context, t Token, _ user) error {
		page, err := s.provider.client.streams(ctx, t, "/streams", url.Values{"user_login": logins})
		streams = page.Items
		return err
	})
	return streams, err
}
