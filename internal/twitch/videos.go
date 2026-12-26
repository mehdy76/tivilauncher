package twitch

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

// VideoKind is what a video comes from.
type VideoKind string

const (
	VideoAll       VideoKind = ""
	VideoArchive   VideoKind = "archive" // a past stream
	VideoHighlight VideoKind = "highlight"
	VideoUpload    VideoKind = "upload"
)

// Video is one that can be watched again.
type Video struct {
	ID          string    `json:"id"`
	Kind        VideoKind `json:"kind"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Thumbnail   string    `json:"thumbnail"` // empty while Twitch prepares it
	Published   int64     `json:"published"` // in milliseconds since 1970
	Seconds     int       `json:"seconds"`
	Views       int       `json:"views"`
	Language    string    `json:"language"`
}

type rawVideo struct {
	ID          string    `json:"id"`
	Kind        VideoKind `json:"type"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Thumbnail   string    `json:"thumbnail_url"`
	Created     string    `json:"created_at"`
	Published   string    `json:"published_at"`
	Duration    string    `json:"duration"` // such as 1h2m3s
	Views       int       `json:"view_count"`
	Language    string    `json:"language"`
}

// Videos returns the videos of a channel, the last first.
func (s *Service) Videos(ctx context.Context, channelID string, kind VideoKind, cursor string) (page Page[Video], err error) {
	query, err := ofChannel("user_id", channelID, cursor)
	if err != nil {
		return page, err
	}
	switch kind {
	case VideoAll:
	case VideoArchive, VideoHighlight, VideoUpload:
		query.Set("type", string(kind))
	default:
		return page, fmt.Errorf("%w: kind of video", ErrInvalid)
	}
	err = s.ask(ctx, func(ctx context.Context, t Token, _ user) error {
		var raw list[rawVideo]
		err := s.provider.client.helix(ctx, t, "/videos", query, &raw)
		page = convert(raw, video)
		return err
	})
	return page, err
}

func ofChannel(parameter, id, cursor string) (url.Values, error) {
	if !idPattern.MatchString(id) {
		return nil, fmt.Errorf("%w: channel", ErrInvalid)
	}
	query, err := paging(cursor)
	if err == nil {
		query.Set(parameter, id)
	}
	return query, err
}

func video(r rawVideo) (Video, bool) {
	v := Video{
		ID: r.ID, Kind: r.Kind, Title: strings.TrimSpace(r.Title), Description: strings.TrimSpace(r.Description),
		Thumbnail: image(r.Thumbnail, 320, 180), // the only size there is
		Published: date(r.Published), Views: r.Views, Language: r.Language,
	}
	if v.Published == 0 {
		v.Published = date(r.Created)
	}
	if length, err := time.ParseDuration(r.Duration); err == nil {
		v.Seconds = int(length.Seconds())
	}
	return v, idPattern.MatchString(r.ID)
}

// Clip is a short extract that a viewer made.
type Clip struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Creator   string `json:"creator"`
	Thumbnail string `json:"thumbnail"` // empty when there is none
	Created   int64  `json:"created"`   // in milliseconds since 1970
	Seconds   int    `json:"seconds"`
	Views     int    `json:"views"`
	Language  string `json:"language"`
}

type rawClip struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Creator   string  `json:"creator_name"`
	Thumbnail string  `json:"thumbnail_url"`
	Created   string  `json:"created_at"`
	Duration  float64 `json:"duration"`
	Views     int     `json:"view_count"`
	Language  string  `json:"language"`
}

// Clips returns the clips of a channel, the most watched first.
func (s *Service) Clips(ctx context.Context, channelID, cursor string) (page Page[Clip], err error) {
	query, err := ofChannel("broadcaster_id", channelID, cursor)
	if err != nil {
		return page, err
	}
	err = s.ask(ctx, func(ctx context.Context, t Token, _ user) error {
		var raw list[rawClip]
		err := s.provider.client.helix(ctx, t, "/clips", query, &raw)
		page = convert(raw, clip)
		return err
	})
	return page, err
}

func clip(r rawClip) (Clip, bool) {
	return Clip{
		ID: r.ID, Title: strings.TrimSpace(r.Title), Creator: r.Creator, Thumbnail: image(r.Thumbnail, 480, 272),
		Created: date(r.Created), Seconds: int(math.Round(r.Duration)), Views: r.Views, Language: r.Language,
	}, clipPattern.MatchString(r.ID)
}
