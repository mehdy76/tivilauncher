// Package twitch signs in to Twitch with a code shown on the TV, and follows
// which of the user's channels are live. It also browses the other channels, and
// writes in their chat. It only uses the official API.
package twitch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"tivilauncher/internal/source"
)

const (
	// Sessions made by older versions only have the first one.
	followsScope = "user:read:follows"
	chatScope    = "user:write:chat"
	scopes       = followsScope + " " + chatScope

	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
	maxBody     = 1 << 20
	maxItems    = 100 // the most Twitch returns, or takes, at once
)

var (
	// errRejected means that Twitch itself, not something on the way, refuses
	// the token, the code or the application.
	errRejected = errors.New("rejected by Twitch")
	// errExpired is an errRejected that a refresh may solve.
	errExpired   = fmt.Errorf("%w: %w", errRejected, source.ErrExpired)
	errForbidden = fmt.Errorf("%w: forbidden", errRejected)
	errTooLarge  = fmt.Errorf("%w: too large", errRejected)
	errPending   = errors.New("waiting for the user")
	errSlowDown  = errors.New("asked too often")
)

// RateLimitError means that Twitch wants fewer requests.
type RateLimitError struct {
	Wait time.Duration // before asking again, 0 when Twitch does not say
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("too many requests to Twitch, wait %s", e.Wait.Round(time.Second))
}

func (e *RateLimitError) Unwrap() error { return errSlowDown }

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
	ID     string   `json:"user_id"`
	Login  string   `json:"login"`
	Scopes []string `json:"scopes"`
}

// client speaks to Twitch as a public application: it has no secret.
type client struct {
	id      string
	http    *http.Client
	authURL string
	apiURL  string
	now     func() time.Time

	mu      sync.Mutex
	limited time.Time // no request to the API before
}

func newClient(id string) *client {
	return &client{
		id: id, http: &http.Client{Timeout: 15 * time.Second}, now: time.Now,
		authURL: "https://id.twitch.tv/oauth2", apiURL: "https://api.twitch.tv/helix",
	}
}

func (c *client) deviceCode(ctx context.Context) (deviceCode, error) {
	var code deviceCode
	err := c.post(ctx, "/device", url.Values{"client_id": {c.id}, "scopes": {scopes}}, &code)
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
		"client_id": {c.id}, "scopes": {scopes}, "device_code": {device}, "grant_type": {deviceGrant},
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
	if err == nil && !idPattern.MatchString(u.ID) {
		err = errors.New("incomplete validation response")
	}
	return u, err
}

// helix asks the API for something.
func (c *client) helix(ctx context.Context, t Token, path string, query url.Values, out any) error {
	if err := c.mayAsk(); err != nil {
		return err
	}
	return c.get(ctx, c.apiURL+path+"?"+query.Encode(), "Bearer "+t.Access, out)
}

// helixPost gives something to the API.
func (c *client) helixPost(ctx context.Context, t Token, path string, in, out any) error {
	if err := c.mayAsk(); err != nil {
		return err
	}
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiURL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+t.Access)
	request.Header.Set("Client-Id", c.id)
	return c.do(request, out)
}

// mayAsk fails while Twitch has asked for a rest: insisting would only make it
// longer.
func (c *client) mayAsk() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if wait := c.limited.Sub(c.now()); wait > 0 {
		return &RateLimitError{Wait: wait}
	}
	return nil
}

// maxRest is how long Twitch may ask to wait: its limits are per minute.
const maxRest = time.Minute

// rateLimit reads when to ask again. The clock of Twitch is used rather than the
// one of the PC, which may be wrong.
func (c *client) rateLimit(header http.Header) error {
	reset, err := strconv.ParseInt(header.Get("Ratelimit-Reset"), 10, 64)
	if err != nil {
		return &RateLimitError{}
	}
	// Some refusals have nothing to do with the general limit.
	if left, err := strconv.Atoi(header.Get("Ratelimit-Remaining")); err == nil && left > 0 {
		return &RateLimitError{}
	}
	now, err := http.ParseTime(header.Get("Date"))
	if err != nil {
		now = c.now()
	}
	wait := min(max(time.Unix(reset, 0).Sub(now), time.Second), maxRest)
	c.mu.Lock()
	c.limited = c.now().Add(wait)
	c.mu.Unlock()
	return &RateLimitError{Wait: wait}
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
	if failure := (*url.Error)(nil); errors.As(err, &failure) {
		// Without the address, which tells what the user looks for.
		return fmt.Errorf("cannot reach Twitch: %w", failure.Err)
	}
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return err
	}
	if len(body) > maxBody {
		return errors.New("oversized answer from Twitch")
	}
	if response.StatusCode == http.StatusOK {
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("unreadable answer from Twitch: %w", err)
		}
		return nil
	}
	var failure struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &failure)
	switch {
	case failure.Message == "authorization_pending":
		return errPending
	case failure.Message == "slow_down":
		return errSlowDown
	case response.StatusCode == http.StatusTooManyRequests:
		return c.rateLimit(response.Header)
	case failure.Message == "":
		// A proxy or a login page of the network.
	case response.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("%w: %s", errExpired, failure.Message)
	case response.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %s", errForbidden, failure.Message)
	case response.StatusCode == http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %s", errTooLarge, failure.Message)
	case response.StatusCode == http.StatusBadRequest:
		return fmt.Errorf("%w: %s (%d)", errRejected, failure.Message, response.StatusCode)
	}
	return fmt.Errorf("status %d from Twitch", response.StatusCode)
}
