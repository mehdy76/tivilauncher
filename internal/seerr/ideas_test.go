package seerr

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// names of the ideas, and how many times the lists were asked.
func (b *bench) ideas() (movies, series []string, asked int) {
	s := b.state()
	for _, i := range s.Ideas.Movies {
		movies = append(movies, i.Title.Title)
	}
	for _, i := range s.Ideas.Series {
		series = append(series, i.Title.Title)
	}
	b.server.mu.Lock()
	defer b.server.mu.Unlock()
	for _, path := range b.server.asked {
		if strings.HasPrefix(path, "GET /discover/") {
			asked++
		}
	}
	return movies, series, asked
}

// Dune is in the library already: only the other film is an idea. Every page of the
// fake server is the same, and nothing shows twice.
func TestIdeas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := ready(t)
		if data, _ := json.Marshal(b.state()); !strings.Contains(string(data), `"ideas":{"movies":null,"series":null}`) {
			t.Errorf("before: %s", data)
		}
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		go b.Run(ctx)
		synctest.Wait()
		movies, _, first := b.ideas()
		if !slices.Equal(movies, []string{"Odd"}) || first == 0 {
			t.Fatalf("films %q after %d requests", movies, first)
		}
		time.Sleep(ideasEvery / 2)
		if _, _, asked := b.ideas(); asked != first {
			t.Errorf("asked again: %d, then %d", first, asked)
		}
		time.Sleep(ideasEvery)
		synctest.Wait()
		if _, _, asked := b.ideas(); asked != 2*first {
			t.Errorf("not read again: %d, then %d", first, asked)
		}
		// What is requested leaves. What fails to refresh stays.
		b.server.mu.Lock()
		b.server.answer = 201
		b.server.mu.Unlock()
		shown := b.state().Ideas.Movies
		call[string](t, b, "request", `{"kind":"movie","id":5}`)
		if movies, _, _ := b.ideas(); len(movies) != 0 || shown[0].Title.Title != "Odd" {
			t.Errorf("films %q, and the page had %v", movies, shown)
		}
		if err := b.forget(); err != nil {
			t.Fatal(err)
		}
		if s := b.state(); s.Ideas.Movies != nil || s.Ideas.Series != nil {
			t.Errorf("kept %+v", s)
		}
	})
}

func TestIdeasStayWhenTheServerIsOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := ready(t)
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		go b.Run(ctx)
		synctest.Wait()
		b.server.mu.Lock()
		b.server.down = true
		b.server.mu.Unlock()
		time.Sleep(2 * ideasEvery)
		synctest.Wait()
		if movies, _, _ := b.ideas(); b.state().Status != statusOffline || len(movies) != 1 {
			t.Errorf("%s with %q", b.state().Status, movies)
		}
	})
}

// A server that was just chosen is not waited for.
func TestIdeasAfterConnect(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := newBench(t, "", nil)
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		go b.Run(ctx)
		synctest.Wait()
		if got := call[string](t, b, "connect", `{"address":"192.168.1.10","key":"`+goodOne+`"}`); got != "" {
			t.Fatal(got)
		}
		synctest.Wait()
		if movies, _, _ := b.ideas(); len(movies) != 1 {
			t.Errorf("films %q", movies)
		}
	})
}

// One list that fails hides nothing of the other, and is not asked for every minute.
func TestIdeasOfOneListOnly(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := ready(t)
		b.server.series = func() bool { return false }
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		go b.Run(ctx)
		time.Sleep(24 * time.Hour)
		synctest.Wait()
		movies, _, _ := b.ideas()
		if n := strings.Count(b.log.String(), "level=WARN"); len(movies) != 1 || n > 110 {
			t.Errorf("films %q, %d warnings in a day", movies, n)
		}
	})
}

// A film requested while the series are read does not come back.
func TestIdeaRequestedMeanwhile(t *testing.T) {
	b := ready(t)
	b.tell(b.client, nil)
	b.server.series = func() bool {
		b.asked(Movie, 5)
		return true
	}
	b.findIdeas(t.Context())
	if movies, _, asked := b.ideas(); len(movies) != 0 || asked == 0 {
		t.Errorf("films %q after %d requests", movies, asked)
	}
}
