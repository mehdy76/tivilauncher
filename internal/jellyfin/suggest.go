package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

const (
	suggestTimeout = 6 * time.Second // nothing else waits longer for them
	suggestTime    = 3 * time.Hour   // the server draws others each time: a row must not change under the eyes
	suggestLength  = 20
	perReason      = 6 // films advised for the same reason
)

// ideas are what the server advises to one user.
type ideas struct {
	user  string
	items []Item
	until time.Time
}

// suggested returns what the server advises, the films close to those watched
// first. It fails only when nothing answers.
func (c *client) suggested(ctx context.Context, s session) ([]Item, error) {
	ctx, cancel := context.WithTimeout(ctx, suggestTimeout)
	defer cancel()
	var films []struct{ Items []dto } // one list for each reason
	var others struct{ Items []dto }
	var filmsErr, othersErr error
	var both sync.WaitGroup
	both.Go(func() {
		query := url.Values{"userId": {s.UserID}, "categoryLimit": {"6"}, "itemLimit": {fmt.Sprint(perReason)}}
		filmsErr = c.do(ctx, http.MethodGet, "/Movies/Recommendations?"+query.Encode(), s, nil, &films)
	})
	both.Go(func() {
		query := url.Values{
			"userId": {s.UserID}, "mediaType": {"Video"}, "type": {"Movie,Series"}, "limit": {fmt.Sprint(suggestLength)},
		}
		othersErr = c.do(ctx, http.MethodGet, "/Items/Suggestions?"+query.Encode(), s, nil, &others)
	})
	both.Wait()
	if filmsErr != nil && othersErr != nil {
		return nil, errors.Join(filmsErr, othersErr)
	}
	var list []dto
	for i := range perReason { // the best of each reason, then the second ones
		for _, reason := range films {
			if i < len(reason.Items) {
				list = append(list, reason.Items[i])
			}
		}
	}
	list = append(list, others.Items...)
	seen := map[string]bool{}
	list = slices.DeleteFunc(list, func(d dto) bool {
		drop := seen[d.ID] || d.UserData.Played
		seen[d.ID] = true
		return drop
	})
	items := c.items(list)
	return items[:min(len(items), suggestLength)], nil
}

// suggested returns the ideas of the last hours, or new ones. An old server, or a slow
// one, gives none: the other rows do without.
func (p *provider) suggested(ctx context.Context, s session) []Item {
	now := time.Now()
	if p.ideas.user != s.UserID {
		p.ideas = ideas{user: s.UserID}
	}
	if now.Before(p.ideas.until) {
		return p.ideas.items
	}
	if items, err := p.client.suggested(ctx, s); err == nil {
		p.ideas.items, p.ideas.until = items, now.Add(suggestTime)
	}
	return p.ideas.items
}

// without leaves out what is in another row.
func without(items, other []Item) []Item {
	return slices.DeleteFunc(slices.Clone(items), func(item Item) bool {
		return slices.ContainsFunc(other, func(o Item) bool { return o.ID == item.ID })
	})
}
