// Package youtube signs in to a Google account with a code shown on the TV, and
// follows the latest videos of the channels it is subscribed to. It only uses the
// official API, which gives neither the recommendations nor the history.
package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"tivilauncher/internal/source"
)

const (
	scope       = "https://www.googleapis.com/auth/youtube.readonly"
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
	maxBody     = 4 << 20
)

var (
	errSlowDown = errors.New("asked too often")
	errDenied   = errors.New("the user refused")
	errGrant    = errors.New("the code or the session is no longer accepted")
	errClient   = errors.New("the identifier or its secret is refused")
	errDisabled = fmt.Errorf("%w: the YouTube Data API is not enabled for the identifier", source.ErrRefused)
	errQuota    = errors.New("the quota of the day is used up")
	errNotFound = errors.New("not found")
)

// session is what a sign-in gives. It must never be logged.
type session struct {
	ClientID string `json:"clientId"` // the only one that can renew it
	Access   string `json:"access"`
	Refresh  string `json:"refresh"`
}

type client struct {
	credentials Credentials
	http        *http.Client
	authURL     string
	apiURL      string
}

func newClient(c Credentials) *client {
	return &client{
		credentials: c, http: &http.Client{Timeout: 15 * time.Second},
		authURL: "https://oauth2.googleapis.com", apiURL: "https://www.googleapis.com/youtube/v3",
	}
}

type deviceCode struct {
	Device   string `json:"device_code"`
	User     string `json:"user_code"`
	URL      string `json:"verification_url"`
	Expires  int    `json:"expires_in"`
	Interval int    `json:"interval"`
}

func (c *client) deviceCode(ctx context.Context) (deviceCode, error) {
	var code deviceCode
	err := c.post(ctx, "/device/code", url.Values{"client_id": {c.credentials.ClientID}, "scope": {scope}}, &code)
	if err != nil {
		return code, err
	}
	if link, err := url.Parse(code.URL); err != nil || link.Scheme != "https" || code.Device == "" || code.User == "" {
		return code, errors.New("unexpected device code response")
	}
	return code, nil
}

func (c *client) tokenFor(ctx context.Context, device string) (session, error) {
	s, err := c.token(ctx, url.Values{"device_code": {device}, "grant_type": {deviceGrant}})
	if err == nil && s.Refresh == "" {
		err = errors.New("incomplete token response")
	}
	return s, err
}

func (c *client) refresh(ctx context.Context, old session) (session, error) {
	s, err := c.token(ctx, url.Values{"refresh_token": {old.Refresh}, "grant_type": {"refresh_token"}})
	if s.Refresh == "" { // Google keeps the same one
		s.Refresh = old.Refresh
	}
	return s, err
}

func (c *client) token(ctx context.Context, form url.Values) (session, error) {
	form.Set("client_id", c.credentials.ClientID)
	form.Set("client_secret", c.credentials.ClientSecret)
	var answer struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	if err := c.post(ctx, "/token", form, &answer); err != nil {
		return session{}, err
	}
	if answer.Access == "" {
		return session{}, errors.New("incomplete token response")
	}
	return session{ClientID: c.credentials.ClientID, Access: answer.Access, Refresh: answer.Refresh}, nil
}

func (c *client) revoke(ctx context.Context, s session) error {
	return c.post(ctx, "/revoke", url.Values{"token": {s.Refresh}}, nil)
}

func (c *client) post(ctx context.Context, path string, form url.Values, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.authURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, body, err := c.do(request)
	if err != nil {
		return err
	}
	if status == http.StatusOK {
		return decode(body, out)
	}
	var failure struct {
		Error string `json:"error"`
		Code  string `json:"error_code"`
	}
	_ = json.Unmarshal(body, &failure)
	switch failure.Error {
	case "authorization_pending":
		return source.ErrPending
	case "slow_down":
		return errSlowDown
	case "access_denied":
		return errDenied
	case "expired_token", "invalid_grant":
		return errGrant
	case "invalid_client", "unauthorized_client", "deleted_client":
		return fmt.Errorf("%w: %s", errClient, failure.Error)
	}
	return fmt.Errorf("status %d from Google %s%s", status, failure.Error, failure.Code)
}

// get asks the API for something.
func (c *client) get(ctx context.Context, s session, path string, query url.Values, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.apiURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+s.Access)
	status, body, err := c.do(request)
	if err != nil {
		return err
	}
	if status == http.StatusOK {
		return decode(body, out)
	}
	var failure struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &failure)
	reason := ""
	if len(failure.Error.Errors) > 0 {
		reason = failure.Error.Errors[0].Reason
	}
	switch {
	case reason == "": // a proxy or a login page of the network
	case status == http.StatusUnauthorized:
		return source.ErrExpired
	case status == http.StatusNotFound:
		return errNotFound
	case reason == "accessNotConfigured":
		return errDisabled
	case reason == "quotaExceeded" || reason == "dailyLimitExceeded":
		return errQuota
	}
	return fmt.Errorf("status %d from YouTube %s", status, reason)
}

func (c *client) do(request *http.Request) (status int, body []byte, err error) {
	response, err := c.http.Do(request)
	if failure := (*url.Error)(nil); errors.As(err, &failure) {
		// Without the address, which tells what the user watches.
		return 0, nil, fmt.Errorf("cannot reach Google: %w", failure.Err)
	}
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	body, err = io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err == nil && len(body) > maxBody {
		err = errors.New("oversized answer from Google")
	}
	return response.StatusCode, body, err
}

func decode(body []byte, out any) error {
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("unreadable answer from Google: %w", err)
	}
	return nil
}
