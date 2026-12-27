package youtube

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	pageSize    = 50  // the most YouTube returns, or takes, at once
	maxChannels = 500 // each one costs a request
	perChannel  = 10
	maxVideos   = 150 // looked at, before leaving the Shorts out
	rowLength   = 20
	parallel    = 8
	recent      = 24 * time.Hour
	// The API does not tell a Short from a video, but none is longer.
	shortest = 3 * time.Minute
	// Many songs are no longer than a Short: a search only drops the briefest.
	shortestFound = time.Minute
	maxFound      = 25
)

// Video is something to watch.
type Video struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Channel   string    `json:"channel"`
	Image     string    `json:"image"` // empty when there is none
	Published time.Time `json:"published"`
	Seconds   int       `json:"seconds"` // 0 for a live stream
	Live      bool      `json:"live"`

	channelID string
	category  string // as YouTube numbers them
}

// Channel is one that the user is subscribed to.
type Channel struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"` // empty when there is none
}

// Items are the rows shown, the latest video first.
type Items struct {
	Recent   []Video   `json:"recent"` // of the last 24 hours
	Earlier  []Video   `json:"earlier"`
	Channels []Channel `json:"channels"` // by name
	// Suggested are chosen here: YouTube gives its recommendations to no program.
	Suggested []Video `json:"suggested"`
}

type found struct {
	id        string
	published time.Time
}

// latest returns the rows, and how many units of quota they cost: YouTube counts
// one for each request.
func (p *provider) latest(ctx context.Context, s session, now time.Time) (Items, int, error) {
	var cost atomic.Int64
	get := func(ctx context.Context, path string, query url.Values, out any) error {
		cost.Add(1)
		return p.client.get(ctx, s, path, query, out)
	}
	items, all, err := collect(ctx, get, now)
	if err == nil {
		items.Suggested = p.suggested(ctx, get, items, all, now)
	}
	return items, int(cost.Load()), err
}

// channel returns the latest videos of a single one.
func (c *client) channel(ctx context.Context, s session, id string) ([]Video, error) {
	get := func(ctx context.Context, path string, query url.Values, out any) error {
		return c.get(ctx, s, path, query, out)
	}
	playlists, err := uploads(ctx, get, []Channel{{ID: id}})
	if err != nil || len(playlists) == 0 {
		return nil, err
	}
	list, err := playlist(ctx, get, playlists[0], pageSize)
	if err != nil {
		return nil, err
	}
	videos, err := details(ctx, get, list, shortest)
	latestFirst(videos)
	return videos, err
}

// search looks into all of YouTube, the most relevant video first. Google only
// allows 100 of them a day, for all the users of the identifier.
func (c *client) search(ctx context.Context, s session, text string) ([]Video, error) {
	get := func(ctx context.Context, path string, query url.Values, out any) error {
		return c.get(ctx, s, path, query, out)
	}
	var page struct {
		Items []struct {
			ID struct {
				VideoID string `json:"videoId"`
			} `json:"id"`
		} `json:"items"`
	}
	query := url.Values{"part": {"snippet"}, "type": {"video"}, "maxResults": {strconv.Itoa(maxFound)}, "q": {text}}
	if err := get(ctx, "/search", query, &page); err != nil {
		return nil, err
	}
	var list []found
	for _, item := range page.Items {
		if videoID.MatchString(item.ID.VideoID) {
			list = append(list, found{id: item.ID.VideoID})
		}
	}
	return details(ctx, get, list, shortestFound)
}

type getter func(ctx context.Context, path string, query url.Values, out any) error

// collect returns the rows, and every video it looked at.
func collect(ctx context.Context, get getter, now time.Time) (Items, []Video, error) {
	channels, err := subscriptions(ctx, get)
	if err != nil {
		return Items{}, nil, err
	}
	playlists, err := uploads(ctx, get, channels)
	if err != nil {
		return Items{}, nil, err
	}
	list, err := newest(ctx, get, playlists)
	if err != nil {
		return Items{}, nil, err
	}
	videos, err := details(ctx, get, list, shortest)
	if err != nil {
		return Items{}, nil, err
	}
	latestFirst(videos)
	items := Items{Recent: []Video{}, Earlier: []Video{}, Channels: channels}
	for _, v := range videos {
		row := &items.Earlier
		if v.Live || now.Sub(v.Published) < recent {
			row = &items.Recent
		}
		if len(*row) < rowLength {
			*row = append(*row, v)
		}
	}
	return items, videos, nil
}

func subscriptions(ctx context.Context, get getter) (channels []Channel, err error) {
	query := url.Values{"part": {"snippet"}, "mine": {"true"}, "order": {"alphabetical"}, "maxResults": {strconv.Itoa(pageSize)}}
	for len(channels) < maxChannels {
		var page struct {
			Next  string `json:"nextPageToken"`
			Items []struct {
				Snippet struct {
					Title      string               `json:"title"`
					Thumbnails map[string]thumbnail `json:"thumbnails"`
					ResourceID struct {
						ChannelID string `json:"channelId"`
					} `json:"resourceId"`
				} `json:"snippet"`
			} `json:"items"`
		}
		if err := get(ctx, "/subscriptions", query, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if id := item.Snippet.ResourceID.ChannelID; id != "" {
				channels = append(channels, Channel{ID: id, Name: item.Snippet.Title, Image: image(item.Snippet.Thumbnails, avatarSizes)})
			}
		}
		if page.Next == "" {
			break
		}
		query.Set("pageToken", page.Next)
	}
	return channels[:min(len(channels), maxChannels)], nil
}

// uploads returns the playlist of everything that each channel published.
func uploads(ctx context.Context, get getter, channels []Channel) (playlists []string, err error) {
	for chunk := range slices.Chunk(channels, pageSize) {
		ids := make([]string, len(chunk))
		for i, channel := range chunk {
			ids[i] = channel.ID
		}
		var page struct {
			Items []struct {
				Details struct {
					Related struct {
						Uploads string `json:"uploads"`
					} `json:"relatedPlaylists"`
				} `json:"contentDetails"`
			} `json:"items"`
		}
		query := url.Values{"part": {"contentDetails"}, "id": {strings.Join(ids, ",")}, "maxResults": {strconv.Itoa(pageSize)}}
		if err := get(ctx, "/channels", query, &page); err != nil {
			return nil, err
		}
		for _, item := range page.Items {
			if id := item.Details.Related.Uploads; id != "" {
				playlists = append(playlists, id)
			}
		}
	}
	return playlists, nil
}

// newest looks into several playlists at the same time.
func newest(ctx context.Context, get getter, playlists []string) ([]found, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var mu sync.Mutex
	var all []found
	var workers sync.WaitGroup
	queue := make(chan string)
	for range min(parallel, len(playlists)) {
		workers.Go(func() {
			for id := range queue {
				list, err := playlist(ctx, get, id, perChannel)
				if err != nil {
					cancel(err) // only the first one counts
					continue
				}
				mu.Lock()
				all = append(all, list...)
				mu.Unlock()
			}
		})
	}
	for _, id := range playlists {
		if ctx.Err() != nil {
			break
		}
		queue <- id
	}
	close(queue)
	workers.Wait()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	slices.SortFunc(all, func(a, b found) int {
		if order := b.published.Compare(a.published); order != 0 {
			return order
		}
		return strings.Compare(a.id, b.id)
	})
	return all[:min(len(all), maxVideos)], nil
}

func playlist(ctx context.Context, get getter, id string, size int) (list []found, err error) {
	var page struct {
		Items []struct {
			Details struct {
				VideoID   string    `json:"videoId"`
				Published time.Time `json:"videoPublishedAt"` // missing when it is private
			} `json:"contentDetails"`
		} `json:"items"`
	}
	query := url.Values{"part": {"contentDetails"}, "playlistId": {id}, "maxResults": {strconv.Itoa(size)}}
	err = get(ctx, "/playlistItems", query, &page)
	if errors.Is(err, errNotFound) {
		return nil, nil // the channel never published anything
	}
	for _, item := range page.Items {
		if d := item.Details; videoID.MatchString(d.VideoID) && !d.Published.IsZero() {
			list = append(list, found{d.VideoID, d.Published})
		}
	}
	return list, err
}

// videoID keeps identifiers safe to put in an address, and on a command line.
var videoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

type thumbnail struct {
	URL string `json:"url"`
}

// videoPage is what YouTube says about videos.
type videoPage struct {
	Items []struct {
		ID      string `json:"id"`
		Snippet struct {
			Title      string               `json:"title"`
			Channel    string               `json:"channelTitle"`
			ChannelID  string               `json:"channelId"`
			Category   string               `json:"categoryId"`
			Published  time.Time            `json:"publishedAt"`
			Live       string               `json:"liveBroadcastContent"`
			Thumbnails map[string]thumbnail `json:"thumbnails"`
		} `json:"snippet"`
		Details struct {
			Duration string `json:"duration"`
		} `json:"contentDetails"`
	} `json:"items"`
}

// videos drops what is not worth showing: streams to come, and what is not longer
// than tooShort.
func (p videoPage) videos(tooShort time.Duration) (videos []Video) {
	for _, item := range p.Items {
		live, length := item.Snippet.Live == "live", duration(item.Details.Duration)
		if item.Snippet.Live == "upcoming" || (!live && length <= tooShort) || !videoID.MatchString(item.ID) {
			continue
		}
		v := Video{
			ID: item.ID, Title: item.Snippet.Title, Channel: item.Snippet.Channel, Published: item.Snippet.Published,
			Image: image(item.Snippet.Thumbnails, pictureSizes), Live: live,
			channelID: item.Snippet.ChannelID, category: item.Snippet.Category,
		}
		if !live {
			v.Seconds = int(length / time.Second)
		}
		videos = append(videos, v)
	}
	return videos
}

// details keeps the order of the list. It drops the same as videoPage.videos.
func details(ctx context.Context, get getter, list []found, tooShort time.Duration) (videos []Video, err error) {
	for chunk := range slices.Chunk(list, pageSize) {
		ids := make([]string, len(chunk))
		for i, f := range chunk {
			ids[i] = f.id
		}
		var page videoPage
		query := url.Values{"part": {"snippet,contentDetails"}, "id": {strings.Join(ids, ",")}, "maxResults": {strconv.Itoa(pageSize)}}
		if err := get(ctx, "/videos", query, &page); err != nil {
			return nil, err
		}
		for _, v := range page.videos(tooShort) {
			if slices.Contains(ids, v.ID) {
				videos = append(videos, v)
			}
		}
	}
	place := make(map[string]int, len(list))
	for i, f := range list {
		place[f.id] = i
	}
	slices.SortStableFunc(videos, func(a, b Video) int { return place[a.ID] - place[b.ID] })
	return videos, nil
}

func latestFirst(videos []Video) {
	slices.SortStableFunc(videos, func(a, b Video) int { return b.Published.Compare(a.Published) })
}

// Sharp enough on a TV first, and no larger than needed.
var (
	pictureSizes = []string{"standard", "high", "medium", "default"}
	avatarSizes  = []string{"medium", "high", "default"}
)

func image(all map[string]thumbnail, sizes []string) string {
	for _, name := range sizes {
		if address := all[name].URL; strings.HasPrefix(address, "https://") {
			return address
		}
	}
	return ""
}

var iso8601 = regexp.MustCompile(`^P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// duration reads the likes of PT1H2M3S, and gives 0 for anything else.
func duration(text string) (total time.Duration) {
	parts := iso8601.FindStringSubmatch(text)
	if parts == nil {
		return 0
	}
	for i, unit := range []time.Duration{7 * 24 * time.Hour, 24 * time.Hour, time.Hour, time.Minute, time.Second} {
		n, _ := strconv.Atoi(parts[i+1]) // nothing is 0
		total += time.Duration(n) * unit
	}
	return total
}
