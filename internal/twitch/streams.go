package twitch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"tivilauncher/internal/source"
)

// Stream is a live channel.
type Stream struct {
	ChannelID string   `json:"channelId"`
	Login     string   `json:"login"`
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Game      string   `json:"game"`
	GameID    string   `json:"gameId"` // empty without a category
	Viewers   int      `json:"viewers"`
	Thumbnail string   `json:"thumbnail"` // empty when there is none
	Language  string   `json:"language"`  // ISO 639-1, or "other"
	Started   int64    `json:"started"`   // in milliseconds since 1970, or 0
	Tags      []string `json:"tags"`
	// Labels are the warnings of the channel, such as "Gambling". They are not
	// known for State, nor for FollowedChannels.
	Labels []string `json:"labels"`
	Mature bool     `json:"mature"` // has a warning
}

type rawStream struct {
	ChannelID string   `json:"user_id"`
	Login     string   `json:"user_login"`
	Name      string   `json:"user_name"`
	Title     string   `json:"title"`
	Game      string   `json:"game_name"`
	GameID    string   `json:"game_id"`
	Viewers   int      `json:"viewer_count"`
	Thumbnail string   `json:"thumbnail_url"`
	Language  string   `json:"language"`
	Started   string   `json:"started_at"`
	Tags      []string `json:"tags"`
	Mature    bool     `json:"is_mature"` // always false since Twitch has labels
}

func (c *client) stream(s rawStream) (Stream, bool) {
	stream := Stream{
		ChannelID: s.ChannelID, Login: s.Login, Name: s.Name, Title: strings.TrimSpace(s.Title),
		Game: s.Game, GameID: s.GameID, Viewers: s.Viewers, Thumbnail: c.thumbnail(s.Thumbnail),
		Language: s.Language, Started: date(s.Started), Tags: notNil(s.Tags), Labels: []string{}, Mature: s.Mature,
	}
	if !idPattern.MatchString(s.GameID) {
		stream.GameID = ""
	}
	return stream, loginPattern.MatchString(s.Login) && idPattern.MatchString(s.ChannelID)
}

func (s *Stream) label(labels []string) {
	s.Labels = notNil(labels)
	s.Mature = s.Mature || len(labels) > 0
}

func (c *client) streams(ctx context.Context, t Token, path string, query url.Values) (Page[Stream], error) {
	var raw list[rawStream]
	if err := c.helix(ctx, t, path, query, &raw); err != nil {
		return Page[Stream]{}, err
	}
	return convert(raw, c.stream), nil
}

// followedStreams returns live channels, the most watched first.
func (c *client) followedStreams(ctx context.Context, t Token, userID string) ([]Stream, error) {
	page, err := c.streams(ctx, t, "/streams/followed", url.Values{"user_id": {userID}, "first": {fmt.Sprint(maxItems)}})
	return page.Items, err
}

// StreamFilter narrows Streams. Its zero value keeps everything.
type StreamFilter struct {
	CategoryID string   `json:"categoryId"`
	Languages  []string `json:"languages"` // any of them; ISO 639-1, or "other"
}

// Streams returns live channels, followed or not, the most watched first. An
// empty cursor gives the first page.
func (s *Service) Streams(ctx context.Context, filter StreamFilter, cursor string) (page Page[Stream], err error) {
	query, err := paging(cursor)
	if err != nil {
		return Page[Stream]{}, err
	}
	if filter.CategoryID != "" {
		if !idPattern.MatchString(filter.CategoryID) {
			return Page[Stream]{}, fmt.Errorf("%w: category", ErrInvalid)
		}
		query.Set("game_id", filter.CategoryID)
	}
	if len(filter.Languages) > maxItems {
		return Page[Stream]{}, fmt.Errorf("%w: too many languages", ErrInvalid)
	}
	for _, language := range slices.Sorted(slices.Values(filter.Languages)) {
		if !languagePattern.MatchString(language) {
			return Page[Stream]{}, fmt.Errorf("%w: language", ErrInvalid)
		}
		query.Add("language", language)
	}
	err = s.ask(ctx, func(ctx context.Context, t Token, _ user) error {
		page, err = cached(&s.cache, "streams?"+query.Encode(), func() (Page[Stream], error) {
			page, err := s.provider.client.streams(ctx, t, "/streams", query)
			if err != nil {
				return page, err
			}
			return page, s.provider.client.labelStreams(ctx, t, page.Items)
		})
		return err
	})
	return page, err
}

// labelStreams asks for the warnings of channels, which Twitch does not give with
// the streams.
func (c *client) labelStreams(ctx context.Context, t Token, streams []Stream) error {
	ids := make([]string, 0, len(streams))
	for _, s := range streams {
		ids = append(ids, s.ChannelID)
	}
	infos, err := c.channelInfos(ctx, t, ids)
	for i := range streams {
		streams[i].label(infos[streams[i].ChannelID].Labels)
	}
	return ifSerious(ctx, err)
}

// ifSerious drops the errors of a request that only adds details to a list.
func ifSerious(ctx context.Context, err error) error {
	if ctx.Err() != nil || errors.Is(err, source.ErrExpired) {
		return err
	}
	return nil
}
