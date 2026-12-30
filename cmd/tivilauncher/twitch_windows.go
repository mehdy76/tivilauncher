package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"sync"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/assistant"
	"tivilauncher/internal/atomicfile"
	"tivilauncher/internal/config"
	"tivilauncher/internal/source"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/twitch"
)

// The methods below browse Twitch, for the page. It asks when the user gets there,
// and words the errors itself: they are only logged here.

// TwitchStreams returns live channels, followed or not, in the language of the
// settings.
func (l *Launcher) TwitchStreams(ctx context.Context, categoryID, cursor string) (twitch.Page[twitch.Stream], error) {
	filter := twitch.StreamFilter{CategoryID: categoryID}
	l.mu.Lock()
	language := l.cfg.Twitch.Language
	l.mu.Unlock()
	if language != config.LanguageAll {
		filter.Languages = []string{language}
	}
	page, err := l.twitch.Streams(ctx, filter, cursor)
	return page, l.twitchError("streams", err)
}

// TwitchCategories returns the most watched ones first.
func (l *Launcher) TwitchCategories(ctx context.Context, cursor string) (twitch.Page[twitch.Category], error) {
	page, err := l.twitch.Categories(ctx, cursor)
	return page, l.twitchError("categories", err)
}

// TwitchFound is what a search gives.
type TwitchFound struct {
	Channels   []twitch.FoundChannel `json:"channels"`
	Categories []twitch.Category     `json:"categories"`
}

// TwitchSearch looks for channels and categories at the same time.
func (l *Launcher) TwitchSearch(ctx context.Context, text string) (TwitchFound, error) {
	var channels twitch.Page[twitch.FoundChannel]
	var categories twitch.Page[twitch.Category]
	var errs [2]error
	var searches sync.WaitGroup
	searches.Go(func() { channels, errs[0] = l.twitch.SearchChannels(ctx, text, false, "") })
	searches.Go(func() { categories, errs[1] = l.twitch.SearchCategories(ctx, text, "") })
	searches.Wait()
	found := TwitchFound{Channels: channels.Items, Categories: categories.Items}
	if found.Channels == nil {
		found.Channels = []twitch.FoundChannel{}
	}
	if found.Categories == nil {
		found.Categories = []twitch.Category{}
	}
	// Half of the results are better than none.
	if errs[0] != nil && errs[1] != nil {
		return found, l.twitchError("search", errs[0])
	}
	return found, nil
}

// TwitchFollowed returns all the channels that the user follows.
func (l *Launcher) TwitchFollowed(ctx context.Context, cursor string) (twitch.Page[twitch.FollowedChannel], error) {
	page, err := l.twitch.FollowedChannels(ctx, cursor)
	return page, l.twitchError("followed channels", err)
}

// TwitchChannel returns the page of a channel.
func (l *Launcher) TwitchChannel(ctx context.Context, login string) (twitch.Channel, error) {
	channel, err := l.twitch.Channel(ctx, login)
	return channel, l.twitchError("channel", err)
}

// TwitchVideos returns the past streams and other videos of a channel.
func (l *Launcher) TwitchVideos(ctx context.Context, channelID, cursor string) (twitch.Page[twitch.Video], error) {
	page, err := l.twitch.Videos(ctx, channelID, twitch.VideoAll, cursor)
	return page, l.twitchError("videos", err)
}

// TwitchClips returns the clips of a channel.
func (l *Launcher) TwitchClips(ctx context.Context, channelID, cursor string) (twitch.Page[twitch.Clip], error) {
	page, err := l.twitch.Clips(ctx, channelID, cursor)
	return page, l.twitchError("clips", err)
}

// chatSignIn is why TwitchSay refuses when the session does not allow to write.
const chatSignIn = "sign-in"

// TwitchSay writes in a chat. It returns why the message was not shown, or "".
func (l *Launcher) TwitchSay(ctx context.Context, channelID, text string) (string, error) {
	sent, err := l.twitch.SendMessage(ctx, channelID, text)
	switch {
	case errors.Is(err, twitch.ErrChatNotGranted), errors.Is(err, source.ErrSignedOut), errors.Is(err, source.ErrSessionOver):
		return chatSignIn, nil
	case err != nil:
		return "", l.twitchError("chat", err)
	case sent.Sent:
		return "", nil
	case sent.Reason == "":
		return "unknown", nil
	}
	return sent.Reason, nil
}

// twitchError logs what went wrong, unless the page has just given up.
func (l *Launcher) twitchError(what string, err error) error {
	if err != nil && !errors.Is(err, context.Canceled) {
		l.log.Warn("Twitch", "asked", what, "error", err)
	}
	return err
}

// Play shows a live channel, a video or a clip in the player. One that is open goes
// from what it plays to that by itself, for a channel to stay while the next one
// shows its advertisement.
func (l *Launcher) Play(kind, id string) error { return l.play(kind, id, false) }

// PlayBeside adds a live channel to those that the player shows.
func (l *Launcher) PlayBeside(login string) error { return l.play("channel", login, true) }

func (l *Launcher) play(kind, id string, beside bool) error {
	valid := map[string]func(string) bool{
		"channel": twitch.ValidLogin, "video": twitch.ValidVideo, "clip": twitch.ValidClip,
	}[kind]
	if valid == nil || !valid(id) {
		return fmt.Errorf("nothing to play: %s %q", kind, id)
	}
	l.mu.Lock()
	l.channel = ""
	if kind == "channel" {
		l.channel = id
	}
	if !l.isAdding() {
		l.multi.adding = nil // the user went elsewhere since: what was in the corner stays behind
	}
	ui, chat := l.cfg.UI, l.cfg.Twitch.Chat
	l.mu.Unlock()
	l.hush()
	what := "--" + kind + "=" + id
	var err error
	if l.isOpen(playerID) && l.apps.Window(playerID) != 0 {
		err = l.bring(playerID, what, "--beside="+strconv.FormatBool(beside))
	} else {
		l.closed(playerID)
		err = l.apps.Open(playerID, what, "--language", ui.Language, "--theme", ui.Theme, "--highlight="+ui.Highlight, "--scale="+strconv.Itoa(ui.Scale), "--chat="+strconv.FormatBool(chat), "--device="+l.device())
	}
	if err == nil {
		l.added()
	}
	if err == nil && kind == "channel" {
		l.media.Played(assistant.Choice{Source: assistant.SourceTwitch, ID: id, Title: id, Live: true})
	}
	return err
}

// addStream is what the player asks for: the Twitch screens, to choose a channel. What
// plays goes on in the corner meanwhile.
func (l *Launcher) addStream() { l.toList(false) }

// leavePlayer is Back in the player: the same screens, to watch something else instead.
func (l *Launcher) leavePlayer() { l.toList(true) }

func (l *Launcher) toList(leaving bool) {
	l.mu.Lock()
	ready := l.multi.stage.Main() == playerID && l.multi.stage.Layer() != stage.Page
	corner := l.multi.stage.Corner()
	lost := l.multi.stage.Layer() == stage.Page
	l.mu.Unlock()
	if l.updating() {
		return
	}
	if !ready {
		if lost {
			l.comeForward() // the player still has the remote, although the page shows
		}
		return
	}
	l.cornerUnder(playerID, screenTwitch, func() {
		// Once for all: what the page says is what happens.
		replacing := leaving || !twitch.HasRoom(filepath.Dir(l.livesFile))
		l.mu.Lock()
		l.multi.adding = &adding{corner, replacing, leaving}
		l.mu.Unlock()
	})
}

// cornerUnder puts a player in the corner and shows a screen of the page. ready is
// called once the screen is there.
func (l *Launcher) cornerUnder(id, screen string, ready func()) {
	l.hush()
	l.setMenu(Menu{})
	l.CloseVoice(false)
	l.CancelPending()
	l.Cancel()
	l.setScreen(screen)
	ready()
	l.arrange(func(s *stage.Stage) {
		s.Leave() // for no other application to take its place
		s.ToCorner(id)
	})
	l.showHome()
}

// isAdding needs l.mu. The user may have gone elsewhere meanwhile.
func (l *Launcher) isAdding() bool {
	s := &l.multi.stage
	return l.multi.adding != nil && l.screen == screenTwitch && s.Layer() == stage.Page && s.Corner() == playerID
}

// added puts back in the corner what was there before a channel was chosen.
func (l *Launcher) added() {
	l.mu.Lock()
	last := l.multi.adding
	l.multi.adding = nil
	l.mu.Unlock()
	if last != nil && last.corner != "" && l.isOpen(last.corner) {
		l.arrange(func(s *stage.Stage) {
			if s.Main() == playerID && s.Corner() == "" {
				s.ToCorner(last.corner)
			}
		})
	}
}

// left puts back in the corner what the player took the place of, now that it is closed.
func (l *Launcher) left() {
	l.mu.Lock()
	last := l.multi.adding
	l.multi.adding = nil
	l.mu.Unlock()
	if last != nil && last.corner != "" && l.isOpen(last.corner) {
		l.arrange(func(s *stage.Stage) {
			if s.Corner() == "" && s.Main() != last.corner {
				s.ToCorner(last.corner)
			}
		})
	}
}

// twitchChanged tells the page, and the player: it has no session of its own.
func (l *Launcher) twitchChanged() {
	l.publish()
	lives, err := json.Marshal(twitch.Lives(l.twitch.State().Items))
	l.livesMu.Lock()
	defer l.livesMu.Unlock()
	if err != nil || bytes.Equal(lives, l.lives) {
		return
	}
	if err := atomicfile.Write(l.livesFile, lives); err != nil {
		l.log.Warn("the player does not know who is live", "error", err)
		return
	}
	l.lives = lives
}

// player is the state of the program that plays Twitch.
func player(channel string, state apps.State) Player {
	return Player{Channel: channel, Status: state.Status, Reason: state.Reason}
}
