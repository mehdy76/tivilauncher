package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"tivilauncher/internal/assistant"
	"tivilauncher/internal/config"
	"tivilauncher/internal/jellyfin"
	"tivilauncher/internal/plain"
	"tivilauncher/internal/source"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/twitch"
	"tivilauncher/internal/youtube"
)

// assistantTools is all that the assistant can do: search, play, and open an
// application. Nothing here can stop the PC, sign out or change a setting: what it
// hears may come from a film, and what it reads from a stranger.
func (l *Launcher) assistantTools(question, language string) assistant.Toolbox {
	m := assistant.Media{
		Search: l.searchMedia, Mine: l.mediaList, Named: l.youtube.Named, Play: l.playSoon, Open: l.openSoon, Memory: &l.media, World: l.world(language),
	}
	for _, app := range l.appList() {
		switch {
		case app.Source == config.SourceJellyfin && l.jellyfin.State().Status != source.StatusUnconfigured:
			m.Sources = append(m.Sources, assistant.SourceJellyfin)
		case app.Source == config.SourceYouTube && l.youtube.State().Status != source.StatusUnconfigured:
			m.Sources = append(m.Sources, assistant.SourceYouTube)
		case app.View == config.ViewTwitch && l.twitch.State().Status != source.StatusUnconfigured:
			m.Sources = append(m.Sources, assistant.SourceTwitch)
		}
		if !app.Hidden && !l.absent(app) && app.View != config.ViewAssistant {
			m.Apps = append(m.Apps, assistant.App{ID: app.ID, Name: app.Name})
		}
	}
	slices.Sort(m.Sources)
	m.Sources = slices.Compact(m.Sources)
	return assistant.NewMediaTools(m, question, language)
}

func (l *Launcher) searchMedia(ctx context.Context, from, text string, everywhere bool) (choices []assistant.Choice, err error) {
	switch from {
	case assistant.SourceJellyfin:
		var items []jellyfin.Item
		items, err = l.SearchJellyfin(ctx, text)
		for _, i := range items {
			choices = append(choices, itemChoice(i))
		}
	case assistant.SourceYouTube:
		var videos []youtube.Video
		videos, err = l.SearchYouTube(ctx, text, everywhere)
		for _, v := range videos {
			choices = append(choices, videoChoice(v))
		}
	case assistant.SourceTwitch:
		var page twitch.Page[twitch.FoundChannel]
		page, err = l.twitch.SearchChannels(ctx, text, false, "")
		err = l.twitchError("assistant", err)
		choices = liveChannels(page.Items, text)
	}
	if errors.Is(err, source.ErrSignedOut) || errors.Is(err, source.ErrSessionOver) {
		err = assistant.ErrUnavailable
	}
	return choices, err
}

func itemChoice(i jellyfin.Item) assistant.Choice {
	c := assistant.Choice{Source: assistant.SourceJellyfin, ID: i.ID, Title: i.Title, Year: i.Year, Image: i.Image, Series: i.Series}
	if i.Subtitle != "" {
		c.By = i.Subtitle
		if i.Episode > 0 {
			c.By = fmt.Sprintf("S%d E%d", i.Season, i.Episode)
		}
	}
	return c
}

func videoChoice(v youtube.Video) assistant.Choice {
	return assistant.Choice{
		Source: assistant.SourceYouTube, ID: v.ID, Title: v.Title, By: v.Channel, Length: v.Seconds, Live: v.Live, Image: v.Image,
		Published: v.Published.Local().Format("2006-01-02"),
	}
}

// mediaList gives what the rows of the home screen already hold: it asks nobody.
func (l *Launcher) mediaList(list string) (choices []assistant.Choice) {
	const each = 4 // of a source, for the others to have a place
	switch list {
	case assistant.ListResume:
		for _, i := range l.jellyfin.State().Items.Resume {
			choices = append(choices, itemChoice(i))
		}
	case assistant.ListNew:
		videos := l.youtube.State().Items
		for _, v := range firsts(slices.Concat(videos.Recent, videos.Earlier), each) {
			choices = append(choices, videoChoice(v))
		}
		for _, i := range firsts(l.jellyfin.State().Items.Latest, each) {
			choices = append(choices, itemChoice(i))
		}
	case assistant.ListLive:
		for _, s := range l.twitch.State().Items {
			choices = append(choices, assistant.Choice{Source: assistant.SourceTwitch, ID: s.Login, Title: s.Name, By: s.Game, Live: true, Image: s.Thumbnail})
		}
	}
	return choices
}

func firsts[T any](list []T, n int) []T { return list[:min(len(list), n)] }

// liveChannels keeps those that can be watched now. The one with that very name
// comes first: Twitch puts more popular ones before.
func liveChannels(found []twitch.FoundChannel, text string) (choices []assistant.Choice) {
	name := strings.Join(plain.Words(text), "")
	exact := 0
	for _, c := range found {
		if !c.Live {
			continue
		}
		choice := assistant.Choice{Source: assistant.SourceTwitch, ID: c.Login, Title: c.Name, By: c.Game, Live: true, Image: c.Avatar}
		if strings.Join(plain.Words(c.Name), "") == name || c.Login == name {
			choices = slices.Insert(choices, exact, choice)
			exact++
		} else {
			choices = append(choices, choice)
		}
	}
	return choices
}

// playSoon and openSoon leave the user the time to refuse, over an application.
func (l *Launcher) playSoon(c assistant.Choice) error {
	return l.disturbs(soonPlay, c.Title, func() error { return l.playChoice(c) })
}

func (l *Launcher) openSoon(id string) error {
	if l.layer() == stage.Card {
		return l.Soon(soonOpen, id)
	}
	return l.Open(id)
}

func (l *Launcher) playChoice(c assistant.Choice) (err error) {
	switch c.Source {
	case assistant.SourceJellyfin:
		err = l.PlayItem(c.ID)
	case assistant.SourceYouTube:
		err = l.PlayVideo(c.ID)
	case assistant.SourceTwitch:
		err = l.Play("channel", c.ID)
	default:
		err = errors.New("unknown source")
	}
	if err != nil {
		l.log.Error("the assistant cannot play", "source", c.Source, "error", err)
	}
	return err
}
