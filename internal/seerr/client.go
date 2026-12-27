// Package seerr browses the films and the series that a Seerr server knows, and
// requests them there. Seerr goes on from Overseerr and Jellyseerr.
package seerr

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	apiPath = "/api/v1"
	maxBody = 8 << 20
	timeout = 20 * time.Second
	probing = 8 * time.Second
)

// client talks to one server, with its key.
type client struct {
	base string // no final slash
	key  string // it must never be logged
	http *http.Client
}

func newClient(base, key string, transport http.RoundTripper) *client {
	return &client{base: base, key: key, http: &http.Client{
		Timeout: timeout, Transport: transport,
		// The key must only go to the server that was chosen.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("the server redirects: use its final address")
		},
	}}
}

// statusError is an answer other than a success.
type statusError struct {
	status  int
	message string // of the server
}

func (e statusError) Error() string {
	return strings.TrimSpace(fmt.Sprintf("Seerr answered %d %s", e.status, e.message))
}

// errNotSeerr is an answer of something else, such as the page of a router.
var errNotSeerr = errors.New("this is not the answer of a Seerr server")

// encode writes a query the way the server takes it: it refuses a "+" and the
// parameters that it does not know.
func encode(query url.Values) string {
	return strings.ReplaceAll(query.Encode(), "+", "%20")
}

// do sends body, if any, and reads the answer into answer, if any.
func (c *client) do(ctx context.Context, method, path string, query url.Values, body, answer any) (status int, err error) {
	var sent io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		sent = bytes.NewReader(data)
	}
	address := c.base + apiPath + path
	if len(query) > 0 {
		address += "?" + encode(query)
	}
	request, err := http.NewRequestWithContext(ctx, method, address, sent)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if c.key != "" {
		request.Header.Set("X-Api-Key", c.key)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return 0, err
	}
	if len(data) > maxBody {
		return 0, errors.New("the answer is too long")
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		var refusal struct{ Message, Error string }
		_ = json.Unmarshal(data, &refusal) // a proxy answers something else
		return response.StatusCode, statusError{response.StatusCode, refusal.Message + refusal.Error}
	}
	if answer != nil && response.StatusCode != http.StatusNoContent {
		if err := json.Unmarshal(data, answer); err != nil {
			return response.StatusCode, fmt.Errorf("%w: %w", errNotSeerr, err)
		}
	}
	return response.StatusCode, nil
}

// probe finds the final address of a server, without the key: it may redirect to
// https, on the same host.
func probe(ctx context.Context, base string, transport http.RoundTripper) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probing)
	defer cancel()
	final := base
	c := newClient(base, "", transport)
	c.http.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		path, ok := strings.CutSuffix(next.URL.Path, apiPath+"/status")
		if len(via) > 3 || !ok || next.URL.Hostname() != via[0].URL.Hostname() {
			return errNotSeerr
		}
		if via[0].URL.Scheme == "https" && next.URL.Scheme != "https" {
			return errNotSeerr
		}
		final = next.URL.Scheme + "://" + next.URL.Host + path
		return nil
	}
	var answer struct{ Version string }
	_, err := c.do(ctx, http.MethodGet, "/status", url.Values{"checkUpdateAvailable": {"false"}}, nil, &answer)
	var refused statusError
	if errors.As(err, &refused) && refused.status < 500 || err == nil && answer.Version == "" {
		err = errNotSeerr
	}
	return final, err
}

// check tells whether the key is good.
func (c *client) check(ctx context.Context) error {
	var user struct{ ID int }
	_, err := c.do(ctx, http.MethodGet, "/auth/me", nil, nil, &user)
	if err == nil && user.ID == 0 {
		err = errNotSeerr
	}
	return err
}

// keyRefused tells whether reading failed because of the key.
func keyRefused(err error) bool {
	var refused statusError
	return errors.As(err, &refused) && (refused.status == http.StatusUnauthorized || refused.status == http.StatusForbidden)
}

// unreachable tells whether the server did not answer, or something else did.
func unreachable(err error) bool {
	var refused statusError
	if errors.As(err, &refused) {
		return refused.status >= http.StatusBadGateway && refused.status <= http.StatusGatewayTimeout
	}
	return err != nil && !errors.Is(err, context.Canceled)
}

// Lists that may be browsed, and where they are. The language is not a choice of
// words for the ones without it: it would keep the films made in it.
var lists = map[string]struct {
	path     string
	language bool
}{
	"trending": {"/discover/trending", true},
	"movies":   {"/discover/movies", false},
	"series":   {"/discover/tv", false},
	"upcoming": {"/discover/movies/upcoming", true},
}

func (c *client) browse(ctx context.Context, list string, page int, language string) (Page, error) {
	chosen, ok := lists[list]
	if !ok {
		return Page{}, fmt.Errorf("unknown list %q", list)
	}
	query := url.Values{"page": {strconv.Itoa(max(1, page))}}
	if chosen.language {
		query.Set("language", language)
	}
	return c.titles(ctx, chosen.path, query, map[string]string{"movies": Movie, "upcoming": Movie, "series": Series}[list])
}

func (c *client) search(ctx context.Context, text string, page int, language string) (Page, error) {
	return c.titles(ctx, "/search", url.Values{"query": {text}, "page": {strconv.Itoa(max(1, page))}, "language": {language}}, "")
}

// lastPage is where TMDB stops, whatever number of pages it tells.
const lastPage = 500

// titles leaves out people and collections. kind is that of all of them, if known.
func (c *client) titles(ctx context.Context, path string, query url.Values, kind string) (Page, error) {
	var answer listDTO
	if _, err := c.do(ctx, http.MethodGet, path, query, nil, &answer); err != nil {
		return Page{}, err
	}
	page := Page{Items: []Title{}, Page: answer.Page, Pages: min(answer.TotalPages, lastPage)}
	for _, dto := range answer.Results {
		if dto.MediaType == "" {
			dto.MediaType = kind
		}
		if t := dto.title(dto.MediaType); t.valid() {
			page.Items = append(page.Items, t)
		}
	}
	return page, nil
}

func (c *client) title(ctx context.Context, kind string, id int, language string) (detailDTO, error) {
	var answer detailDTO
	if (kind != Movie && kind != Series) || id <= 0 {
		return answer, fmt.Errorf("unknown title %q %d", kind, id)
	}
	_, err := c.do(ctx, http.MethodGet, "/"+kind+"/"+strconv.Itoa(id), url.Values{"language": {language}}, nil, &answer)
	if err == nil && answer.ID != id {
		err = errNotSeerr
	}
	return answer, err
}

type tomatoesDTO struct{ CriticsScore, AudienceScore int }

// ratings asks other sites, through the server. Many titles have none.
func (c *client) ratings(ctx context.Context, kind string, id int) (Ratings, error) {
	if (kind != Movie && kind != Series) || id <= 0 {
		return Ratings{}, fmt.Errorf("unknown title %q %d", kind, id)
	}
	path := "/" + kind + "/" + strconv.Itoa(id)
	var answer struct {
		tomatoesDTO              // of a series
		RT          *tomatoesDTO // of a film
		IMDb        *struct{ CriticsScore float64 }
	}
	if kind == Movie {
		path += "/ratingscombined"
	} else {
		path += "/ratings"
	}
	status, err := c.do(ctx, http.MethodGet, path, nil, nil, &answer)
	if status == http.StatusNotFound {
		return Ratings{}, nil
	}
	if answer.RT == nil {
		answer.RT = &answer.tomatoesDTO
	}
	r := Ratings{Critics: answer.RT.CriticsScore, Audience: answer.RT.AudienceScore}
	if answer.IMDb != nil {
		r.IMDb = answer.IMDb.CriticsScore
	}
	return r, err
}

const requestsPerPage = 20

type requestsDTO struct {
	PageInfo struct{ Pages int }
	Results  []requestDTO
}

func (c *client) requests(ctx context.Context, page int) (requestsDTO, error) {
	var answer requestsDTO
	_, err := c.do(ctx, http.MethodGet, "/request", url.Values{
		"take": {strconv.Itoa(requestsPerPage)}, "skip": {strconv.Itoa((max(1, page) - 1) * requestsPerPage)},
		"filter": {"all"}, "sort": {"added"},
	}, nil, &answer)
	return answer, err
}

// qualities lists the profiles of the server that takes the requests, and of the one
// that takes those for 4K.
func (c *client) qualities(ctx context.Context, kind string) ([]Quality, error) {
	path, ok := map[string]string{Movie: "/service/radarr", Series: "/service/sonarr"}[kind]
	if !ok {
		return nil, fmt.Errorf("unknown kind %q", kind)
	}
	type server struct {
		ID, ActiveProfileID int
		Is4k, IsDefault     bool
	}
	var servers []server
	if _, err := c.do(ctx, http.MethodGet, path, nil, nil, &servers); err != nil {
		return nil, err
	}
	list := []Quality{}
	for _, fourK := range []bool{false, true} {
		i := slices.IndexFunc(servers, func(s server) bool { return s.IsDefault && s.Is4k == fourK })
		if i < 0 {
			continue
		}
		var answer struct {
			Profiles []struct {
				ID   int
				Name string
			}
		}
		if _, err := c.do(ctx, http.MethodGet, path+"/"+strconv.Itoa(servers[i].ID), nil, nil, &answer); err != nil {
			return nil, err
		}
		for _, p := range answer.Profiles {
			list = append(list, Quality{Server: servers[i].ID, Profile: p.ID, Name: p.Name, FourK: fourK, Usual: p.ID == servers[i].ActiveProfileID})
		}
	}
	return list, nil
}

// Refusals of a request.
const (
	refusedQuota     = "quota"
	refusedDenied    = "denied"
	refusedDuplicate = "duplicate"
	refusedNothing   = "nothing"
	refusedBlocked   = "blocked"
)

// request asks for a film, or for seasons of a series. It returns why the server
// did not take it, if so.
func (c *client) request(ctx context.Context, kind string, id int, seasons []int, quality *Quality) (refusal string, err error) {
	body := map[string]any{"mediaType": kind, "mediaId": id}
	switch {
	case (kind != Movie && kind != Series) || id <= 0:
		return "", fmt.Errorf("unknown title %q %d", kind, id)
	case kind == Series && len(seasons) == 0:
		return refusedNothing, nil
	case kind == Series:
		body["seasons"] = seasons
	}
	// Any profile, even the usual one, takes the place of the rules of the server.
	if quality != nil {
		body["serverId"], body["profileId"], body["is4k"] = quality.Server, quality.Profile, quality.FourK
	}
	status, err := c.do(ctx, http.MethodPost, "/request", nil, body, nil)
	if status == http.StatusAccepted {
		return refusedNothing, nil // a success that made nothing
	}
	var refused statusError
	if !errors.As(err, &refused) {
		return "", err
	}
	message := strings.ToLower(refused.message)
	switch refused.status {
	case http.StatusConflict:
		return refusedDuplicate, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		switch {
		case strings.Contains(message, "quota"):
			return refusedQuota, nil
		case strings.Contains(message, "blocklist"), strings.Contains(message, "blacklist"):
			return refusedBlocked, nil
		}
		return refusedDenied, nil
	}
	return "", err
}

// cancel reports whether the request is gone. One that was approved stays: the server
// would remove it for an administrator, and the download would go on.
func (c *client) cancel(ctx context.Context, id int) (bool, error) {
	path := "/request/" + strconv.Itoa(id)
	var known struct{ ID, Status int }
	_, err := c.do(ctx, http.MethodGet, path, nil, nil, &known)
	if err == nil && (known.ID != id || known.Status != statusPending) {
		return false, nil
	}
	if err == nil {
		_, err = c.do(ctx, http.MethodDelete, path, nil, nil, nil)
	}
	var refused statusError
	if errors.As(err, &refused) && refused.status == http.StatusNotFound {
		return true, nil
	}
	if keyRefused(err) {
		return false, nil
	}
	return err == nil, err
}
