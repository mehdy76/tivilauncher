// Package qbittorrent follows the downloads of a qBittorrent server with its WebUI
// API v2, that of versions 4.1 and later.
package qbittorrent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	dialTimeout    = 5 * time.Second
	requestTimeout = 15 * time.Second // a NAS that checks files is slow
	maxBody        = 32 << 20         // a torrent takes about 2 KB
	banRetry       = 10 * time.Minute // a login during a ban is not read, so it does not extend it
)

// Reasons why Connect refuses. The page translates them.
const (
	Invalid     = "invalid"     // not an address
	Unreachable = "unreachable" // nothing answers
	Refused     = "refused"     // the user or the password is wrong
	Banned      = "banned"      // too many failures: qBittorrent ignores this PC for a while
	Other       = "other"       // something else than qBittorrent answers
	Failed      = "failed"      // it works, but cannot be kept
)

// failure is an error of the server, with one of the reasons above.
type failure struct {
	reason string
	err    error
}

func (f *failure) Error() string { return f.reason + ": " + f.err.Error() }
func (f *failure) Unwrap() error { return f.err }

func fail(reason, format string, args ...any) error {
	return &failure{reason, fmt.Errorf(format, args...)}
}

func reasonOf(err error) string {
	var f *failure
	switch {
	case err == nil:
		return ""
	case errors.As(err, &f):
		return f.reason
	}
	return Unreachable
}

// account is where to ask, and as whom.
type account struct {
	URL      string `json:"url"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// client talks to one server, with one user.
//
// It sends no Referer nor Origin: every version accepts that, and one that a proxy
// makes different from the Host is refused.
type client struct {
	account
	http *http.Client

	mu sync.Mutex // held during a login, for two requests never to try both
	// stopped is why this account was refused. qBittorrent bans an address after 5
	// failures, so one that was refused is not tried again. A ban says nothing of the
	// password: another program of this PC may be the cause.
	stopped string
	tried   time.Time // the last login
	session int       // how many logins succeeded
}

// transport is shared: connections outlive a client.
var transport = func() http.RoundTripper {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = (&net.Dialer{Timeout: dialTimeout}).DialContext
	return t
}()

func newClient(a account, stopped string) *client {
	jar, _ := cookiejar.New(nil) // never fails. The name of the cookie depends on the version
	return &client{account: a, stopped: stopped, http: &http.Client{
		Transport: transport, Jar: jar, Timeout: requestTimeout,
		// qBittorrent never redirects. Something else could, to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *client) send(ctx context.Context, method, path string, form url.Values) (int, []byte, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	r, err := http.NewRequestWithContext(ctx, method, c.URL+"/api/v2/"+path, body)
	if err != nil {
		return 0, nil, err
	}
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Header.Set("User-Agent", "TiviLauncher")
	answer, err := c.http.Do(r)
	if err != nil {
		return 0, nil, fail(Unreachable, "%w", err)
	}
	defer answer.Body.Close()
	data, err := io.ReadAll(io.LimitReader(answer.Body, maxBody+1))
	if err != nil {
		return 0, nil, fail(Unreachable, "%w", err)
	}
	if len(data) > maxBody {
		return 0, nil, fail(Other, "%s: the answer is too long", path)
	}
	return answer.StatusCode, data, nil
}

// errMissing is for what this version does not have.
var errMissing = errors.New("no such endpoint")

// call logs in only when asked to: the server may let this PC in without.
func (c *client) call(ctx context.Context, method, path string, form url.Values) ([]byte, error) {
	c.mu.Lock()
	session := c.session
	c.mu.Unlock()
	status, body, err := c.send(ctx, method, path, form)
	if err == nil && status == http.StatusForbidden { // no session, or an old one
		if err := c.login(ctx, session); err != nil {
			return nil, err
		}
		status, body, err = c.send(ctx, method, path, form)
	}
	switch {
	case err != nil:
		return nil, err
	case status == http.StatusOK || status == http.StatusNoContent:
		return body, nil
	case status == http.StatusNotFound:
		return nil, &failure{Other, errMissing}
	case isGateway(status):
		return nil, fail(Unreachable, "%s: status %d", path, status)
	}
	// 401 is not about the user here: qBittorrent does not accept this name for
	// itself, or a proxy wants its own password.
	return nil, fail(Other, "%s: status %d", path, status)
}

// isGateway tells that a proxy answers for a server that is off.
func isGateway(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

// login opens a session, unless another request has since the one numbered seen.
func (c *client) login(ctx context.Context, seen int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session != seen {
		return nil
	}
	if c.stopped == Banned && time.Since(c.tried) >= banRetry {
		c.stopped = ""
	}
	if c.stopped == "" && (c.User == "" || c.Password == "") {
		c.stopped = Refused // nothing worth sending
	}
	if c.stopped != "" {
		return fail(c.stopped, "not tried again")
	}
	c.tried = time.Now()
	status, body, err := c.send(ctx, http.MethodPost, "auth/login", url.Values{"username": {c.User}, "password": {c.Password}})
	if err != nil {
		return err
	}
	said := strings.TrimSpace(string(body))
	switch {
	case status == http.StatusNoContent || status == http.StatusOK && said == "Ok.": // since 5.2, and before
		c.session++
		return nil
	case status == http.StatusUnauthorized || status == http.StatusOK && said == "Fails.": // the same
		c.stopped = Refused
	case status == http.StatusForbidden:
		c.stopped = Banned
	case isGateway(status):
		return fail(Unreachable, "login: status %d", status)
	default:
		return fail(Other, "login: status %d", status)
	}
	return fail(c.stopped, "login: status %d", status)
}

func (c *client) torrents(ctx context.Context) ([]torrent, error) {
	body, err := c.call(ctx, http.MethodGet, "torrents/info", nil)
	if err != nil {
		return nil, err
	}
	var list []torrent
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, &failure{Other, errors.New("torrents/info: not a list of torrents")}
	}
	return list, nil
}

// A hash, and nothing else: "all" would be every torrent.
var hash = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

// pause stops a torrent, or starts it again. Version 5 renamed both.
func (c *client) pause(ctx context.Context, id string, on bool) error {
	if !hash.MatchString(id) {
		return errors.New("not a torrent")
	}
	names := []string{"start", "resume"}
	if on {
		names = []string{"stop", "pause"}
	}
	form := url.Values{"hashes": {id}}
	_, err := c.call(ctx, http.MethodPost, "torrents/"+names[0], form)
	if errors.Is(err, errMissing) {
		_, err = c.call(ctx, http.MethodPost, "torrents/"+names[1], form)
	}
	return err
}
