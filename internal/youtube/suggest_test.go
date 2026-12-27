package youtube

import (
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

var now = time.Date(2026, 1, 1, 20, 0, 0, 0, time.UTC)

// named makes a video of a channel and a category, published some days ago.
func named(id, channel, category, title string, days int) Video {
	return Video{ID: id, Title: title, channelID: channel, category: category, Published: now.AddDate(0, 0, -days)}
}

func TestRanking(t *testing.T) {
	order := func(pool []Video, t taste) string { return fmt.Sprint(ids(suggest(pool, t, now))) }
	pool := []Video{named("a", "x", "music", "One", 1), named("b", "y", "games", "Two", 1), named("c", "z", "news", "Three", 1)}

	for name, test := range map[string]struct {
		taste taste
		want  string
	}{
		"nothing known: the most popular": {taste{}, "[a b c]"},
		"the usual category":              {taste{share: map[string]float64{"games": 0.7, "news": 0.1}}, "[b a c]"},
		"a channel started lately":        {taste{launched: []launch{{Video: "old", Channel: "z"}}}, "[c a b]"},
		"a followed channel":              {taste{followed: map[string]bool{"y": true}}, "[b a c]"},
		"words of what was started":       {taste{launched: []launch{{Video: "old", Title: "the three of us"}}}, "[a c b]"},
		"other rows and what was started": {taste{hidden: map[string]bool{"a": true}, launched: []launch{{Video: "b"}}}, "[c]"},
	} {
		if got := order(pool, test.taste); got != test.want {
			t.Errorf("%s: %s, not %s", name, got, test.want)
		}
	}
	if got := order([]Video{named("old", "x", "", "", 60), named("new", "y", "", "", 0)}, taste{}); got != "[new old]" {
		t.Errorf("age: %s", got)
	}
	if got := order(append(pool, pool...), taste{}); got != "[a b c]" {
		t.Errorf("twice in the lists: %s", got)
	}
	if got := suggest(nil, taste{}, now); got == nil || len(got) != 0 {
		t.Errorf("without videos: %v", got)
	}
}

func TestVariety(t *testing.T) {
	var pool []Video
	for i := range 60 { // the first ones all come from the same channel
		channel := "loud"
		if i >= 30 {
			channel = fmt.Sprint("quiet", i)
		}
		pool = append(pool, named(fmt.Sprint(i), channel, "games", "", 1))
	}
	row := suggest(pool, taste{}, now)
	count := func(row []Video, keep func(Video) bool) (n int) {
		for _, v := range row {
			if keep(v) {
				n++
			}
		}
		return n
	}
	if n := count(row, func(v Video) bool { return v.channelID == "loud" }); n < 1 || n > perChannelAt || len(row) != rowLength {
		t.Errorf("%d of the same channel among %d", n, len(row))
	}

	// The subscriptions do not take the whole row.
	followed := map[string]bool{}
	for i := 30; i < 60; i++ {
		followed[fmt.Sprint("quiet", i)] = true
	}
	for i := range 30 {
		pool = append(pool, named(fmt.Sprint("new", i), fmt.Sprint("new", i), "music", "", 1))
	}
	row = suggest(pool, taste{followed: followed}, now)
	if n := count(row, func(v Video) bool { return followed[v.channelID] }); n != rowLength/2 || len(row) != rowLength {
		t.Errorf("%d followed among %d", n, len(row))
	}
}

func TestFavourites(t *testing.T) {
	videos := []Video{named("a", "", "games", "", 0), named("b", "", "games", "", 0), named("c", "", "music", "", 0), named("d", "", "", "", 0)}
	if names, share := favourites(videos, nil); fmt.Sprint(names) != "[games music]" || share["games"] < 0.6 {
		t.Errorf("%v %v", names, share)
	}
	if names, _ := favourites(videos, []launch{{Category: "music"}}); names[0] != "music" {
		t.Errorf("what is watched does not win: %v", names)
	}
}

func TestSuggested(t *testing.T) {
	g := &fakeGoogle{channels: 1, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		// Neither the short one, nor what is in the rows.
		if got := fmt.Sprint(ids(s.State().Items.Suggested)); got != "[popular-1-- popular-2--]" {
			t.Fatalf("suggested %s", got)
		}
		if got := fmt.Sprint(g.popular()); got != "[FR FR10]" { // the second one does not exist
			t.Errorf("popular lists %s", got)
		}
		v, ok := s.Find("popular-1--")
		if !ok {
			t.Fatal("a suggestion cannot be played")
		}
		if err := s.Played(v); err != nil {
			t.Fatal(err)
		}
		time.Sleep(refreshInterval + time.Minute)
		synctest.Wait()
		if got := fmt.Sprint(ids(s.State().Items.Suggested)); got != "[popular-2--]" {
			t.Errorf("suggested %s after watching the other", got)
		}
		if charts := g.popular(); len(charts) != 2 {
			t.Errorf("asked again for the popular lists: %v", charts)
		}
		time.Sleep(popularTime)
		synctest.Wait()
		if charts := g.popular(); len(charts) == 2 || charts[len(charts)-1] != "FR20" { // now also what was watched
			t.Errorf("popular lists %v", charts)
		}
		if n := g.count("/search"); n != 0 {
			t.Errorf("spent %d searches", n)
		}
	})
}

func TestSuggestedWithoutCharts(t *testing.T) {
	g := &fakeGoogle{channels: 1, access: "first", noCharts: true}
	run(t, g, kept("first"), func(s *Service) {
		if items := s.State().Items; len(items.Recent) != 2 || len(items.Suggested) != 0 {
			t.Errorf("items %+v", items)
		}
	})
}

func TestHistory(t *testing.T) {
	store, h := &memory{}, &history{}
	if err := h.open(store); err != nil {
		t.Fatal(err)
	}
	for i := range maxLaunched + 5 {
		if err := h.add(named(fmt.Sprint(i), "c", "10", "T", 0)); err != nil {
			t.Fatal(err)
		}
	}
	_ = h.add(named("20", "c", "10", "T", 0))
	again := &history{}
	if err := again.open(store); err != nil || !slices.Equal(again.list(), h.list()) {
		t.Fatalf("not kept: %v", err)
	}
	if list := again.list(); len(list) != maxLaunched || list[0].Video != "20" || list[1].Video != "34" || list[0].Category != "10" {
		t.Errorf("kept %+v", list)
	}

	g := &fakeGoogle{channels: 1, access: "first"}
	run(t, g, kept("first"), func(s *Service) {
		if err := s.Personalize("BE", store); err != nil {
			t.Fatal(err)
		}
		s.SignOut()
		if data, _ := store.Load(); data != nil || len(s.provider.history.list()) != 0 {
			t.Error("signing out left what was started")
		}
	})
	if err := (&history{}).open(&memory{data: []byte("{")}); err == nil {
		t.Error("accepted something unreadable")
	}
}
