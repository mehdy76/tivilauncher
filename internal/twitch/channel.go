package twitch

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
)

// Channel is the page of a channel.
type Channel struct {
	ID           string   `json:"id"`
	Login        string   `json:"login"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Avatar       string   `json:"avatar"`       // empty when there is none
	OfflineImage string   `json:"offlineImage"` // the same
	Kind         string   `json:"kind"`         // "partner", "affiliate" or empty
	Created      int64    `json:"created"`      // in milliseconds since 1970
	Title        string   `json:"title"`        // now, or the last time
	Game         string   `json:"game"`         // the same
	GameID       string   `json:"gameId"`
	Language     string   `json:"language"`
	Tags         []string `json:"tags"`
	Labels       []string `json:"labels"` // see Stream
	Mature       bool     `json:"mature"`
	Followed     bool     `json:"followed"`
	FollowedAt   int64    `json:"followedAt"` // in milliseconds since 1970, or 0
	Live         *Stream  `json:"live"`       // nil when not live
}

type rawUser struct {
	ID           string `json:"id"`
	Login        string `json:"login"`
	Name         string `json:"display_name"`
	Kind         string `json:"broadcaster_type"`
	Description  string `json:"description"`
	Avatar       string `json:"profile_image_url"`
	OfflineImage string `json:"offline_image_url"`
	Created      string `json:"created_at"`
}

type rawInfo struct {
	ID       string   `json:"broadcaster_id"`
	Language string   `json:"broadcaster_language"`
	Game     string   `json:"game_name"`
	GameID   string   `json:"game_id"`
	Title    string   `json:"title"`
	Tags     []string `json:"tags"`
	Labels   []string `json:"content_classification_labels"`
}

type rawFollow struct {
	ID    string `json:"broadcaster_id"`
	Login string `json:"broadcaster_login"`
	Name  string `json:"broadcaster_name"`
	Since string `json:"followed_at"`
}

// Channel returns the page of the channel with this login. Videos and Clips
// complete it.
func (s *Service) Channel(ctx context.Context, login string) (channel Channel, err error) {
	if !loginPattern.MatchString(login) {
		return channel, fmt.Errorf("%w: login", ErrInvalid)
	}
	err = s.ask(ctx, func(ctx context.Context, t Token, me user) error {
		channel, err = s.provider.client.channel(ctx, t, me.ID, login)
		return err
	})
	return channel, err
}

func (c *client) channel(ctx context.Context, t Token, me, login string) (Channel, error) {
	users, err := c.users(ctx, t, url.Values{"login": {login}})
	if err != nil {
		return Channel{}, err
	}
	if len(users) != 1 || users[0].Login != login || !idPattern.MatchString(users[0].ID) {
		return Channel{}, ErrNotFound
	}
	u := users[0]
	var infos map[string]rawInfo
	var live Page[Stream]
	var follows list[rawFollow]
	err = together(
		func() (err error) {
			infos, err = c.channelInfos(ctx, t, []string{u.ID})
			return err
		},
		func() (err error) {
			live, err = c.streams(ctx, t, "/streams", url.Values{"user_id": {u.ID}})
			return err
		},
		func() error {
			return c.helix(ctx, t, "/channels/followed", url.Values{"user_id": {me}, "broadcaster_id": {u.ID}}, &follows)
		},
	)
	if err != nil {
		return Channel{}, err
	}
	info := infos[u.ID]
	if !idPattern.MatchString(info.GameID) {
		info.GameID = ""
	}
	channel := Channel{
		ID: u.ID, Login: u.Login, Name: u.Name, Description: strings.TrimSpace(u.Description),
		Avatar: image(u.Avatar, 300, 300), OfflineImage: image(u.OfflineImage, 1920, 1080),
		Kind: u.Kind, Created: date(u.Created),
		Title: strings.TrimSpace(info.Title), Game: info.Game, GameID: info.GameID, Language: info.Language,
		Tags: notNil(info.Tags), Labels: notNil(info.Labels), Mature: len(info.Labels) > 0,
	}
	for _, follow := range follows.Data {
		if follow.ID == u.ID {
			channel.Followed, channel.FollowedAt = true, date(follow.Since)
		}
	}
	for _, stream := range live.Items {
		if stream.ChannelID == u.ID {
			stream.label(info.Labels)
			channel.Live = &stream
		}
	}
	return channel, nil
}

// together runs functions at the same time and returns all their errors.
func together(functions ...func() error) error {
	errs := make([]error, len(functions))
	var group sync.WaitGroup
	for i, f := range functions {
		group.Go(func() { errs[i] = f() })
	}
	group.Wait()
	return errors.Join(errs...)
}

func (c *client) users(ctx context.Context, t Token, query url.Values) ([]rawUser, error) {
	var raw list[rawUser]
	err := c.helix(ctx, t, "/users", query, &raw)
	return raw.Data, err
}

// channelInfos returns what is known of channels, by identifier. There may be up
// to maxItems of them.
func (c *client) channelInfos(ctx context.Context, t Token, ids []string) (map[string]rawInfo, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var raw list[rawInfo]
	if err := c.helix(ctx, t, "/channels", url.Values{"broadcaster_id": ids}, &raw); err != nil {
		return nil, err
	}
	infos := make(map[string]rawInfo, len(raw.Data))
	for _, info := range raw.Data {
		infos[info.ID] = info
	}
	return infos, nil
}

// FollowedChannel is a channel that the user follows, live or not.
type FollowedChannel struct {
	ID         string  `json:"id"`
	Login      string  `json:"login"`
	Name       string  `json:"name"`
	Avatar     string  `json:"avatar"`     // empty when there is none
	FollowedAt int64   `json:"followedAt"` // in milliseconds since 1970
	Live       *Stream `json:"live"`       // nil when not live
}

// FollowedChannels returns all the channels that the user follows, the last
// followed first.
func (s *Service) FollowedChannels(ctx context.Context, cursor string) (page Page[FollowedChannel], err error) {
	query, err := paging(cursor)
	if err != nil {
		return page, err
	}
	err = s.ask(ctx, func(ctx context.Context, t Token, me user) error {
		query.Set("user_id", me.ID)
		page, err = s.provider.client.followedChannels(ctx, t, query)
		return err
	})
	return page, err
}

func (c *client) followedChannels(ctx context.Context, t Token, query url.Values) (Page[FollowedChannel], error) {
	var raw list[rawFollow]
	if err := c.helix(ctx, t, "/channels/followed", query, &raw); err != nil {
		return Page[FollowedChannel]{}, err
	}
	var ids []string
	page := convert(raw, func(r rawFollow) (FollowedChannel, bool) {
		ok := loginPattern.MatchString(r.Login) && idPattern.MatchString(r.ID)
		if ok {
			ids = append(ids, r.ID)
		}
		return FollowedChannel{ID: r.ID, Login: r.Login, Name: r.Name, FollowedAt: date(r.Since)}, ok
	})
	if len(ids) == 0 {
		return page, nil
	}
	var users []rawUser
	var live Page[Stream]
	err := together(
		func() (err error) {
			users, err = c.users(ctx, t, url.Values{"id": ids})
			return err
		},
		func() (err error) {
			live, err = c.streams(ctx, t, "/streams", url.Values{"user_id": ids, "first": {fmt.Sprint(maxItems)}})
			return err
		},
	)
	avatars, streams := map[string]string{}, map[string]*Stream{}
	for _, u := range users {
		avatars[u.ID] = image(u.Avatar, 300, 300)
	}
	for _, stream := range live.Items {
		streams[stream.ChannelID] = &stream
	}
	for i := range page.Items {
		channel := &page.Items[i]
		channel.Avatar, channel.Live = avatars[channel.ID], streams[channel.ID]
	}
	return page, ifSerious(ctx, err)
}
