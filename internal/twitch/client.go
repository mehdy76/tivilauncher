// Package twitch signs in to Twitch with a code shown on the TV, and follows
// which of the user's channels are live.
package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	scope       = "user:read:follows"
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
	maxBody     = 1 << 20
	maxStreams  = 100 // the most Twitch returns at once
)

var (
	// errRejected means that Twitch itself, not something on the way, refuses
	// the token, the code or the application.
	errRejected = errors.New("rejected by Twitch")
	// errExpired is an errRejected that a refresh may solve.
	errExpired  = fmt.Errorf("%w: token expired", errRejected)
	errPending  = errors.New("waiting for the user")
	errSlowDown = errors.New("asked too often")
)

// Token is what a sign-in gives. Its text form must never be logged.
type Token struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

// String keeps tokens out of logs, should one be printed by mistake.
func (Token) String() string { return "(token)" }

// GoString does the same for %#v.
func (Token) GoString() string { return "(token)" }

type deviceCode struct {
	Device   string `json:"device_code"`
	User     string `json:"user_code"`
	URL      string `json:"verification_uri"`
	Expires  int    `json:"expires_in"`
	Interval int    `json:"interval"`
}

type user struct {
	ID    string `json:"user_id"`
	Login string `json:"login"`
}

// Stream is a live channel.
type Stream struct {
	Login     string `json:"login"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	Game      string `json:"game"`
	Viewers   int    `json:"viewers"`
	Thumbnail string `json:"thumbnail"` // empty when there is none
}

// client speaks to Twitch as a public application: it has no secret.
type client struct {
	id      string
	http    *http.Client
	authURL string
	apiURL  string
	now     func() time.Time
}

func newClient(id string) *client {
	return &client{
		id: id, http: &http.Client{Timeout: 15 * time.Second}, now: time.Now,
		authURL: "https://id.twitch.tv/oauth2", apiURL: "https://api.twitch.tv/helix",
	}
}

func (c *client) deviceCode(ctx context.Context) (deviceCode, error) {
	var code deviceCode
	err := c.post(ctx, "/device", url.Values{"client_id": {c.id}, "scopes": {scope}}, &code)
	if err != nil {
		return code, err
	}
	if link, err := url.Parse(code.URL); err != nil || link.Scheme != "https" || code.Device == "" || code.User == "" {
		return code, errors.New("unexpected device code response")
	}
	return code, nil
}

func (c *client) tokenFor(ctx context.Context, device string) (Token, error) {
	return c.token(ctx, url.Values{
		"client_id": {c.id}, "scopes": {scope}, "device_code": {device}, "grant_type": {deviceGrant},
	})
}

// refresh trades a refresh token, which only works once, for a new pair.
func (c *client) refresh(ctx context.Context, t Token) (Token, error) {
	return c.token(ctx, url.Values{
		"client_id": {c.id}, "refresh_token": {t.Refresh}, "grant_type": {"refresh_token"},
	})
}

// revoke makes a token useless.
func (c *client) revoke(ctx context.Context, t Token) error {
	return c.post(ctx, "/revoke", url.Values{"client_id": {c.id}, "token": {t.Access}}, nil)
}

func (c *client) token(ctx context.Context, form url.Values) (Token, error) {
	var t Token
	if err := c.post(ctx, "/token", form, &t); err != nil {
		return Token{}, err
	}
	if t.Access == "" || t.Refresh == "" {
		return Token{}, errors.New("incomplete token response")
	}
	return t, nil
}

func (c *client) validate(ctx context.Context, t Token) (user, error) {
	var u user
	err := c.get(ctx, c.authURL+"/validate", "OAuth "+t.Access, &u)
	if err == nil && u.ID == "" {
		err = errors.New("incomplete validation response")
	}
	return u, err
}

var loginPattern = regexp.MustCompile(`^[a-z0-9_]{1,25}$`)

// followedStreams returns live channels, the most watched first.
func (c *client) followedStreams(ctx context.Context, t Token, userID string) ([]Stream, error) {
	var page struct {
		Data []struct {
			Login     string `json:"user_login"`
			Name      string `json:"user_name"`
			Title     string `json:"title"`
			Game      string `json:"game_name"`
			Viewers   int    `json:"viewer_count"`
			Thumbnail string `json:"thumbnail_url"`
		} `json:"data"`
	}
	query := url.Values{"user_id": {userID}, "first": {fmt.Sprint(maxStreams)}}
	if err := c.get(ctx, c.apiURL+"/streams/followed?"+query.Encode(), "Bearer "+t.Access, &page); err != nil {
		return nil, err
	}
	streams := make([]Stream, 0, len(page.Data))
	for _, s := range page.Data {
		if !loginPattern.MatchString(s.Login) {
			continue // it ends up on a command line and in a URL
		}
		streams = append(streams, Stream{
			Login: s.Login, Name: s.Name, Title: strings.TrimSpace(s.Title), Game: s.Game,
			Viewers: s.Viewers, Thumbnail: c.thumbnail(s.Thumbnail),
		})
	}
	return streams, nil
}

// thumbnailPeriod is how often Twitch renews the pictures, at an unchanged
// address: without a parameter, the first one would stay.
const thumbnailPeriod = 5 * time.Minute

func (c *client) thumbnail(template string) string {
	if !strings.HasPrefix(template, "https://static-cdn.jtvnw.net/") {
		return ""
	}
	address := strings.NewReplacer("{width}", "640", "{height}", "360").Replace(template)
	return fmt.Sprintf("%s?t=%d", address, c.now().Unix()/int64(thumbnailPeriod.Seconds()))
}

func (c *client) post(ctx context.Context, path string, form url.Values, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.authURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(request, out)
}

func (c *client) get(ctx context.Context, address, authorization string, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", authorization)
	request.Header.Set("Client-Id", c.id)
	return c.do(request, out)
}

func (c *client) do(request *http.Request, out any) error {
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusOK {
		if out == nil {
			return nil
		}
		return json.Unmarshal(body, out)
	}
	var failure struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &failure)
	switch {
	case failure.Message == "authorization_pending":
		return errPending
	case failure.Message == "slow_down" || response.StatusCode == http.StatusTooManyRequests:
		return errSlowDown
	case failure.Message == "":
		// A proxy or a login page of the network.
	case response.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: %s", errExpired, failure.Message)
	case response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %s (%d)", errRejected, failure.Message, response.StatusCode)
	}
	return fmt.Errorf("status %d from Twitch", response.StatusCode)
}
