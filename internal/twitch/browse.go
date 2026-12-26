package twitch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	pageSize  = 50
	maxCursor = 2048
	maxSearch = 100
)

var (
	// ErrInvalid is given for an argument that Twitch cannot have provided.
	ErrInvalid = errors.New("invalid request")
	// ErrNotFound means that there is no such channel, or that it is suspended.
	ErrNotFound = errors.New("no such channel on Twitch")
)

func paging(cursor string) (url.Values, error) {
	query := url.Values{"first": {fmt.Sprint(pageSize)}}
	if len(cursor) > maxCursor {
		return nil, fmt.Errorf("%w: cursor", ErrInvalid)
	}
	if cursor != "" {
		query.Set("after", cursor)
	}
	return query, nil
}

// Category is a game, or another subject such as "Just Chatting".
type Category struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	BoxArt string `json:"boxArt"` // 285x380, empty when there is none
}

type rawCategory struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	BoxArt string `json:"box_art_url"`
}

func (c *client) categories(ctx context.Context, t Token, path string, query url.Values) (Page[Category], error) {
	var raw list[rawCategory]
	if err := c.helix(ctx, t, path, query, &raw); err != nil {
		return Page[Category]{}, err
	}
	return convert(raw, func(r rawCategory) (Category, bool) {
		return Category{ID: r.ID, Name: r.Name, BoxArt: boxArt(r.BoxArt)}, idPattern.MatchString(r.ID)
	}), nil
}

// Categories returns the categories, the most watched first.
func (s *Service) Categories(ctx context.Context, cursor string) (page Page[Category], err error) {
	query, err := paging(cursor)
	if err != nil {
		return Page[Category]{}, err
	}
	err = s.ask(ctx, func(ctx context.Context, t Token, _ user) error {
		page, err = cached(&s.cache, "categories?"+query.Encode(), func() (Page[Category], error) {
			return s.provider.client.categories(ctx, t, "/games/top", query)
		})
		return err
	})
	return page, err
}

// SearchCategories returns the categories with words that start like the text.
func (s *Service) SearchCategories(ctx context.Context, text, cursor string) (Page[Category], error) {
	query, err := searching(text, cursor)
	if err != nil {
		return Page[Category]{}, err
	}
	var page Page[Category]
	err = s.ask(ctx, func(ctx context.Context, t Token, _ user) error {
		page, err = s.provider.client.categories(ctx, t, "/search/categories", query)
		return err
	})
	return page, err
}

func searching(text, cursor string) (url.Values, error) {
	text = strings.TrimSpace(text)
	if text == "" || !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxSearch {
		return nil, fmt.Errorf("%w: text to search", ErrInvalid)
	}
	query, err := paging(cursor)
	if err == nil {
		query.Set("query", text)
	}
	return query, err
}

// FoundChannel is a channel, live or not. Twitch does not say here how many people
// watch it.
type FoundChannel struct {
	ID       string   `json:"id"`
	Login    string   `json:"login"`
	Name     string   `json:"name"`
	Avatar   string   `json:"avatar"`
	Live     bool     `json:"live"`
	Title    string   `json:"title"` // now, or the last time
	Game     string   `json:"game"`  // the same
	GameID   string   `json:"gameId"`
	Language string   `json:"language"`
	Started  int64    `json:"started"` // in milliseconds since 1970, 0 when not live
	Tags     []string `json:"tags"`
}

// SearchChannels returns the channels with a name that starts like the text. With
// liveOnly, the text may also be in the name of the category.
func (s *Service) SearchChannels(ctx context.Context, text string, liveOnly bool, cursor string) (page Page[FoundChannel], err error) {
	query, err := searching(text, cursor)
	if err != nil {
		return page, err
	}
	query.Set("live_only", fmt.Sprint(liveOnly))
	err = s.ask(ctx, func(ctx context.Context, t Token, _ user) error {
		page, err = s.provider.client.searchChannels(ctx, t, query)
		return err
	})
	return page, err
}

type rawFound struct {
	ID       string   `json:"id"`
	Login    string   `json:"broadcaster_login"`
	Name     string   `json:"display_name"`
	Avatar   string   `json:"thumbnail_url"`
	Live     bool     `json:"is_live"`
	Title    string   `json:"title"`
	Game     string   `json:"game_name"`
	GameID   string   `json:"game_id"`
	Language string   `json:"broadcaster_language"`
	Started  string   `json:"started_at"`
	Tags     []string `json:"tags"`
}

func (c *client) searchChannels(ctx context.Context, t Token, query url.Values) (Page[FoundChannel], error) {
	var raw list[rawFound]
	if err := c.helix(ctx, t, "/search/channels", query, &raw); err != nil {
		return Page[FoundChannel]{}, err
	}
	return convert(raw, func(r rawFound) (FoundChannel, bool) {
		if !idPattern.MatchString(r.GameID) {
			r.GameID = ""
		}
		return FoundChannel{
			ID: r.ID, Login: r.Login, Name: r.Name, Avatar: image(r.Avatar, 300, 300), Live: r.Live,
			Title: strings.TrimSpace(r.Title), Game: r.Game, GameID: r.GameID, Language: r.Language,
			Started: date(r.Started), Tags: notNil(r.Tags),
		}, loginPattern.MatchString(r.Login) && idPattern.MatchString(r.ID)
	}), nil
}
