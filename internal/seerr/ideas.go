package seerr

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

const (
	ideasEvery = 6 * time.Hour
	ideasShown = 20
	ideasPages = 3 // most of what is popular may be in the library already
	wideSize   = "w780"
)

// Idea is something popular that nobody has nor asked for.
type Idea struct {
	Title
	Backdrop string `json:"backdrop"` // empty when there is none
}

// Ideas are for the page that opens first. They are null until read.
type Ideas struct {
	Movies []Idea `json:"movies"`
	Series []Idea `json:"series"`
}

func (c *client) ideas(ctx context.Context, list, kind string) ([]Idea, error) {
	ideas := []Idea{}
	for page := 1; page <= ideasPages && len(ideas) < ideasShown; page++ {
		var answer listDTO
		if _, err := c.do(ctx, http.MethodGet, lists[list].path, url.Values{"page": {strconv.Itoa(page)}}, nil, &answer); err != nil {
			return nil, err
		}
		for _, dto := range answer.Results {
			if dto.MediaType != "" && dto.MediaType != kind { // a collection, for example
				continue
			}
			idea := Idea{dto.title(kind), picture(wideSize, dto.BackdropPath)}
			known := slices.ContainsFunc(ideas, func(i Idea) bool { return i.ID == idea.ID }) // the pages move
			if idea.valid() && idea.Availability == None && !known && len(ideas) < ideasShown {
				ideas = append(ideas, idea)
			}
		}
		if page >= answer.TotalPages {
			break
		}
	}
	return ideas, nil
}

// requested is a title that was asked for while the ideas were being read.
type requested struct {
	kind string
	id   int
}

func without(list []Idea, gone []requested) []Idea {
	// A copy: the page may be reading the other one.
	return slices.DeleteFunc(slices.Clone(list), func(i Idea) bool { return slices.Contains(gone, requested{i.Kind, i.ID}) })
}

// findIdeas reads them again when they are old. A list that fails stays as it was, and
// is asked for again later and later.
func (s *Service) findIdeas(ctx context.Context) {
	language := s.host.Language()
	s.mu.Lock()
	c := s.client
	due := c != nil && s.status == statusReady && (!time.Now().Before(s.dueAt) || s.spoken != language)
	if due {
		s.spoken, s.gone = language, nil
	}
	s.mu.Unlock()
	if !due {
		return
	}
	movies, failed := c.ideas(ctx, "movies", Movie)
	series, err := c.ideas(ctx, "series", Series)
	if failed == nil {
		failed = err
	}
	if failed != nil {
		s.tell(c, failed)
	}
	s.mu.Lock()
	current := s.client == c && ctx.Err() == nil
	if current {
		if movies != nil {
			s.ideas.Movies = without(movies, s.gone)
		}
		if series != nil {
			s.ideas.Series = without(series, s.gone)
		}
		switch {
		case failed == nil:
			s.dueAt, s.patience = time.Now().Add(ideasEvery), 0
		case unreachable(failed):
			s.dueAt = time.Time{} // Run already waits for the server
		default:
			s.patience = min(max(firstRetry, 2*s.patience), lastRetry)
			s.dueAt = time.Now().Add(s.patience)
		}
	}
	s.mu.Unlock()
	if current {
		s.host.Changed()
	}
}

// asked removes what was just requested.
func (s *Service) asked(kind string, id int) {
	s.mu.Lock()
	s.gone = append(s.gone, requested{kind, id})
	s.ideas = Ideas{without(s.ideas.Movies, s.gone), without(s.ideas.Series, s.gone)}
	s.mu.Unlock()
	s.host.Changed()
}
