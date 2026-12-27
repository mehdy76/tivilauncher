// Package jellyfin signs in to a Jellyfin server with Quick Connect, follows
// what the user can resume or discover, and starts it in Jellyfin's own
// application.
package jellyfin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	clientName = "TiviLauncher"
	version    = "1"
	maxBody    = 4 << 20
	rowLength  = 12
	tick       = 100 * time.Nanosecond // the unit of time of Jellyfin
)

// Item is something to watch.
type Item struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`    // of the film or the series
	Subtitle string  `json:"subtitle"` // name of the episode, else empty
	Season   int     `json:"season"`   // 0 when unknown or not an episode
	Episode  int     `json:"episode"`
	Year     int     `json:"year"`
	Minutes  int     `json:"minutes"`  // left to watch, 0 when unknown
	Progress float64 `json:"progress"` // 0 to 1
	Image    string  `json:"image"`    // empty when there is none

	// Series is set for a whole series: playing it starts the next episode.
	Series bool `json:"series"`

	resume int64 // in ticks
}

// Items are the rows shown.
type Items struct {
	Resume []Item `json:"resume"`
	Latest []Item `json:"latest"`
	// Suggested is what the server advises.
	Suggested []Item `json:"suggested"`
}

// session is what signing in gives. It must never be logged.
type session struct {
	Token    string `json:"token"`
	UserID   string `json:"userId"`
	DeviceID string `json:"deviceId"`
	Server   string `json:"server"` // the only one that may receive the token
}

type client struct {
	base   string // no final slash
	device string // name of this PC
	http   *http.Client
}

func newClient(base, device string) *client {
	return &client{
		base: strings.TrimRight(base, "/"), device: device,
		http: &http.Client{
			Timeout: 15 * time.Second,
			// The token must only go to the server that was chosen.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("the server redirects: use its final address")
			},
		},
	}
}

// statusError is an answer other than a success.
type statusError int

func (e statusError) Error() string { return fmt.Sprintf("Jellyfin answered %d", int(e)) }

func hasStatus(err error, status int) bool {
	var e statusError
	return errors.As(err, &e) && int(e) == status
}

type quickConnect struct {
	Secret        string
	Code          string
	Authenticated bool
}

func (c *client) initiate(ctx context.Context, deviceID string) (quickConnect, error) {
	var q quickConnect
	err := c.do(ctx, http.MethodPost, "/QuickConnect/Initiate", session{DeviceID: deviceID}, nil, &q)
	if err == nil && (q.Secret == "" || q.Code == "") {
		err = errors.New("unexpected Quick Connect response")
	}
	return q, err
}

func (c *client) confirmed(ctx context.Context, deviceID, secret string) (bool, error) {
	var q quickConnect
	path := "/QuickConnect/Connect?" + url.Values{"secret": {secret}}.Encode()
	err := c.do(ctx, http.MethodGet, path, session{DeviceID: deviceID}, nil, &q)
	return q.Authenticated, err
}

func (c *client) authenticate(ctx context.Context, deviceID, secret string) (session, error) {
	var answer struct {
		AccessToken string
		User        struct{ ID string }
	}
	s := session{DeviceID: deviceID}
	err := c.do(ctx, http.MethodPost, "/Users/AuthenticateWithQuickConnect", s, map[string]string{"Secret": secret}, &answer)
	if err == nil && (answer.AccessToken == "" || !itemID.MatchString(answer.User.ID)) {
		err = errors.New("incomplete sign-in response")
	}
	s.Token, s.UserID = answer.AccessToken, answer.User.ID
	return s, err
}

func (c *client) logout(ctx context.Context, s session) error {
	return c.do(ctx, http.MethodPost, "/Sessions/Logout", s, nil, nil)
}

// isServer tells whether a Jellyfin server answers, rather than something on
// the way to it.
func (c *client) isServer(ctx context.Context) bool {
	var info struct{ ID, Version string }
	err := c.do(ctx, http.MethodGet, "/System/Info/Public", session{}, nil, &info)
	return err == nil && info.ID != "" && info.Version != ""
}

// dto is the part of Jellyfin's BaseItemDto that is used.
type dto struct {
	ID, Name, Type, SeriesName string
	IndexNumber                int
	ParentIndexNumber          int
	ProductionYear             int
	RunTimeTicks               int64
	ImageTags                  map[string]string
	BackdropImageTags          []string
	ParentBackdropItemID       string
	ParentBackdropImageTags    []string
	UserData                   struct {
		PlaybackPositionTicks int64
		PlayedPercentage      float64
		Played                bool
	}
}

func (c *client) resume(ctx context.Context, s session) ([]Item, error) {
	var page struct{ Items []dto }
	query := url.Values{
		"userId": {s.UserID}, "limit": {fmt.Sprint(rowLength)}, "mediaTypes": {"Video"},
		"enableTotalRecordCount": {"false"},
	}
	err := c.do(ctx, http.MethodGet, "/UserItems/Resume?"+query.Encode(), s, nil, &page)
	return c.items(page.Items), err
}

func (c *client) latest(ctx context.Context, s session) ([]Item, error) {
	var list []dto
	query := url.Values{
		"userId": {s.UserID}, "limit": {fmt.Sprint(rowLength)}, "includeItemTypes": {"Movie,Episode"},
	}
	err := c.do(ctx, http.MethodGet, "/Items/Latest?"+query.Encode(), s, nil, &list)
	return c.items(list), err
}

// search returns the films and series matching a text, the best first.
func (c *client) search(ctx context.Context, s session, text string) ([]Item, error) {
	var page struct{ Items []dto }
	query := url.Values{
		"userId": {s.UserID}, "searchTerm": {text}, "recursive": {"true"}, "includeItemTypes": {"Movie,Series"},
		"limit": {fmt.Sprint(rowLength)}, "enableTotalRecordCount": {"false"},
	}
	err := c.do(ctx, http.MethodGet, "/Items?"+query.Encode(), s, nil, &page)
	return c.items(page.Items), err
}

// nextUp returns the episode to watch for a series, and where it was left.
func (c *client) nextUp(ctx context.Context, s session, seriesID string) (id string, position int64, err error) {
	var page struct{ Items []dto }
	query := url.Values{"userId": {s.UserID}, "seriesId": {seriesID}, "limit": {"1"}}
	if err := c.do(ctx, http.MethodGet, "/Shows/NextUp?"+query.Encode(), s, nil, &page); err != nil {
		return "", 0, err
	}
	if len(page.Items) == 0 || !itemID.MatchString(page.Items[0].ID) {
		// A series watched to the end has none: it starts over.
		id, err = c.firstEpisode(ctx, s, seriesID)
		return id, 0, err
	}
	return page.Items[0].ID, page.Items[0].UserData.PlaybackPositionTicks, nil
}

// firstEpisode returns the episode that opens the first season of a series.
func (c *client) firstEpisode(ctx context.Context, s session, seriesID string) (string, error) {
	var page struct{ Items []dto }
	query := url.Values{"userId": {s.UserID}, "season": {"1"}, "limit": {"1"}}
	path := "/Shows/" + url.PathEscape(seriesID) + "/Episodes?" + query.Encode()
	if err := c.do(ctx, http.MethodGet, path, s, nil, &page); err != nil {
		return "", err
	}
	if len(page.Items) == 0 || !itemID.MatchString(page.Items[0].ID) {
		return "", errors.New("no next episode")
	}
	return page.Items[0].ID, nil
}

// itemID keeps identifiers safe to put in an address.
var itemID = regexp.MustCompile(`^[0-9a-fA-F-]{32,36}$`)

func (c *client) items(list []dto) []Item {
	items := make([]Item, 0, len(list))
	for _, d := range list {
		if !itemID.MatchString(d.ID) {
			continue
		}
		item := Item{
			ID: d.ID, Title: d.Name, Year: d.ProductionYear, Image: c.image(d),
			Progress: min(max(d.UserData.PlayedPercentage/100, 0), 1), resume: d.UserData.PlaybackPositionTicks,
		}
		if left := time.Duration(d.RunTimeTicks-item.resume) * tick; left > 0 && item.resume > 0 {
			item.Minutes = int(left.Round(time.Minute) / time.Minute)
		}
		if d.Type == "Episode" {
			item.Title, item.Subtitle = d.SeriesName, d.Name
			item.Season, item.Episode = d.ParentIndexNumber, d.IndexNumber
		}
		item.Series = d.Type == "Series"
		items = append(items, item)
	}
	return items
}

// image prefers wide pictures: a poster would be cropped to its middle.
func (c *client) image(d dto) string {
	id, kind, tag := d.ID, "", ""
	switch {
	case d.Type == "Episode" && d.ImageTags["Primary"] != "":
		kind, tag = "Primary", d.ImageTags["Primary"]
	case d.ImageTags["Thumb"] != "":
		kind, tag = "Thumb", d.ImageTags["Thumb"]
	case len(d.BackdropImageTags) > 0:
		kind, tag = "Backdrop", d.BackdropImageTags[0]
	case len(d.ParentBackdropImageTags) > 0 && itemID.MatchString(d.ParentBackdropItemID):
		id, kind, tag = d.ParentBackdropItemID, "Backdrop", d.ParentBackdropImageTags[0]
	case d.ImageTags["Primary"] != "":
		kind, tag = "Primary", d.ImageTags["Primary"]
	default:
		return ""
	}
	query := url.Values{"tag": {tag}, "fillWidth": {"640"}, "fillHeight": {"360"}, "quality": {"85"}}
	return c.base + "/Items/" + id + "/Images/" + kind + "?" + query.Encode()
}

type remoteSession struct {
	ID, Client, DeviceName string
	SupportsRemoteControl  bool
	LastActivityDate       time.Time
}

// player returns the session of Jellyfin's application on this PC, never one in
// another room.
func (c *client) player(ctx context.Context, s session) (string, error) {
	var sessions []remoteSession
	query := url.Values{"controllableByUserId": {s.UserID}}
	if err := c.do(ctx, http.MethodGet, "/Sessions?"+query.Encode(), s, nil, &sessions); err != nil {
		return "", err
	}
	sessions = slices.DeleteFunc(sessions, func(r remoteSession) bool {
		return !r.SupportsRemoteControl || !strings.EqualFold(r.DeviceName, c.device) ||
			!strings.HasPrefix(r.Client, "Jellyfin ") || strings.Contains(r.Client, "Web")
	})
	if len(sessions) == 0 {
		return "", errNoPlayer
	}
	return slices.MaxFunc(sessions, func(a, b remoteSession) int {
		return a.LastActivityDate.Compare(b.LastActivityDate)
	}).ID, nil
}

var errNoPlayer = errors.New("the application of Jellyfin is not connected to the server yet")

func (c *client) play(ctx context.Context, s session, sessionID, itemID string, position int64) error {
	query := url.Values{
		"playCommand": {"PlayNow"}, "itemIds": {itemID}, "startPositionTicks": {fmt.Sprint(position)},
	}
	path := "/Sessions/" + url.PathEscape(sessionID) + "/Playing?" + query.Encode()
	return c.do(ctx, http.MethodPost, path, s, nil, nil)
}

func (c *client) do(ctx context.Context, method, path string, s session, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return errors.New("invalid server address")
	}
	authorization := fmt.Sprintf(`MediaBrowser Client="%s", Device="%s", DeviceId="%s", Version="%s"`,
		clientName, url.QueryEscape(c.device), s.DeviceID, version)
	if s.Token != "" {
		authorization += fmt.Sprintf(`, Token="%s"`, s.Token)
	}
	request.Header.Set("Authorization", authorization)
	request.Header.Set("Accept", "application/json")
	if in != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		// Its text would hold the address, thus the Quick Connect secret.
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return err
	}
	defer response.Body.Close()
	if response.StatusCode/100 != 2 {
		return statusError(response.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(out)
}
