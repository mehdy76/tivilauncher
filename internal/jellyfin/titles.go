package jellyfin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"tivilauncher/internal/source"
)

// maxTitles is far more than speech recognition can use.
const maxTitles = 400

// Titles returns the names of the films and series of the library: those last seen
// first, then the latest added.
func (s *Service) Titles(ctx context.Context) ([]string, error) {
	if s.provider == nil {
		return nil, source.ErrSignedOut
	}
	ctx, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()
	var titles []string
	err := s.Do(ctx, func(ctx context.Context, _ []byte) error {
		session := s.provider.current()
		if session.Token == "" {
			return source.ErrSignedOut
		}
		var err error
		titles, err = s.provider.client.titles(ctx, session)
		return err
	})
	return titles, err
}

func (c *client) titles(ctx context.Context, s session) ([]string, error) {
	var page struct{ Items []dto }
	query := url.Values{
		"userId": {s.UserID}, "recursive": {"true"}, "includeItemTypes": {"Movie,Series"},
		"sortBy": {"DatePlayed,DateCreated"}, "sortOrder": {"Descending"}, "enableImages": {"false"},
		"limit": {fmt.Sprint(maxTitles)}, "enableTotalRecordCount": {"false"},
	}
	err := c.do(ctx, http.MethodGet, "/Items?"+query.Encode(), s, nil, &page)
	titles := make([]string, 0, len(page.Items))
	for _, d := range page.Items {
		if d.Name != "" {
			titles = append(titles, d.Name)
		}
	}
	return titles, err
}
