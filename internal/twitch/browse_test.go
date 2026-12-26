package twitch

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"tivilauncher/internal/source"
)

func always(body string) func(*http.Request) reply {
	return func(*http.Request) reply { return reply{body: body} }
}

func refusal(status int, message string) func(*http.Request) reply {
	return func(*http.Request) reply {
		return reply{status: status, body: `{"message":"` + message + `"}`}
	}
}

// signedIn runs a test with a service that already has a session.
func signedIn(t *testing.T, answers map[string]func(*http.Request) reply,
	test func(*testing.T, *fakeTwitch, *Service)) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeTwitch{access: "access0", refresh: "refresh0", answers: answers,
			scopes: []string{followsScope, chatScope}}
		s, logs := start(t, f, &memory{data: []byte(`{"access_token":"access0","refresh_token":"refresh0"}`)})
		expect(t, s, source.StatusReady)
		test(t, f, s)
		if text := logs.String(); strings.Contains(text, "access") || strings.Contains(text, "refresh") {
			t.Errorf("a token was logged: %s", text)
		}
	})
}

// requests returns the queries asked for a path so far.
func (f *fakeTwitch) requests(path string) (queries []url.Values) {
	f.set(func() {
		for _, r := range f.asked {
			if r.URL.Path == path {
				queries = append(queries, r.URL.Query())
			}
		}
	})
	return queries
}

const twoStreams = `{"data":[
	{"user_id":"1","user_login":"one","game_id":"5","started_at":"2026-01-02T03:04:05Z","language":"fr","tags":["a"]},
	{"user_id":"2","user_login":"two","game_id":"no"}],"pagination":{"cursor":"next"}}`

func TestStreams(t *testing.T) {
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/streams": func(r *http.Request) reply {
			if r.URL.Query().Get("after") == "next" {
				return reply{body: `{"data":[],"pagination":{}}`}
			}
			return reply{body: twoStreams}
		},
		"/helix/channels": always(`{"data":[{"broadcaster_id":"2","content_classification_labels":["Gambling"]}]}`),
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		filter := StreamFilter{CategoryID: "5", Languages: []string{"other", "fr"}}
		page, err := s.Streams(t.Context(), filter, "")
		if err != nil || page.Cursor != "next" || len(page.Items) != 2 {
			t.Fatalf("page = %+v, %v", page, err)
		}
		one, two := page.Items[0], page.Items[1]
		if one.Started != time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).UnixMilli() || one.GameID != "5" || one.Mature {
			t.Errorf("first = %+v", one)
		}
		if two.GameID != "" || !two.Mature || !slices.Equal(two.Labels, []string{"Gambling"}) || two.Tags == nil {
			t.Errorf("second = %+v", two)
		}
		query := f.requests("/helix/streams")[0]
		if query.Get("game_id") != "5" || query.Get("first") != "50" || query.Has("after") ||
			!slices.Equal(query["language"], []string{"fr", "other"}) {
			t.Errorf("query = %v", query)
		}

		// Kept for a minute, whatever the order of the languages.
		filter.Languages = []string{"fr", "other"}
		if _, err := s.Streams(t.Context(), filter, ""); err != nil || len(f.requests("/helix/streams")) != 1 {
			t.Errorf("not cached: %v", err)
		}
		f.pass(cacheTime)
		if _, err := s.Streams(t.Context(), filter, ""); err != nil || len(f.requests("/helix/streams")) != 2 {
			t.Errorf("cached for too long: %v", err)
		}

		last, err := s.Streams(t.Context(), filter, "next")
		if err != nil || last.Cursor != "" || last.Items == nil || len(last.Items) != 0 {
			t.Errorf("last page = %+v, %v", last, err)
		}

		s.SignOut()
		synctest.Wait()
		if _, err := s.Streams(t.Context(), filter, ""); !errors.Is(err, source.ErrSignedOut) {
			t.Errorf("a cached list without an account: %v", err)
		}
	})
}

func TestCategoriesAndSearch(t *testing.T) {
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/games/top":         always(`{"data":[{"id":"5","name":"Chess","box_art_url":"https://static-cdn.jtvnw.net/b-{width}x{height}.jpg"},{"id":"x"}]}`),
		"/helix/search/categories": always(`{"data":[{"id":"5","name":"Chess","box_art_url":"https://static-cdn.jtvnw.net/b-52x72.jpg"}],"pagination":{"cursor":"c"}}`),
		"/helix/search/channels": always(`{"data":[
			{"id":"1","broadcaster_login":"one","thumbnail_url":"https://static-cdn.jtvnw.net/u.png","is_live":true,"started_at":"2026-01-02T03:04:05Z"},
			{"id":"2","broadcaster_login":"two","thumbnail_url":"https://evil.example/u.png","started_at":"","game_id":"0x"},
			{"id":"3","broadcaster_login":"Bad Login"}]}`),
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		want := []Category{{ID: "5", Name: "Chess", BoxArt: "https://static-cdn.jtvnw.net/b-285x380.jpg"}}
		for range 2 {
			page, err := s.Categories(t.Context(), "")
			if err != nil || !reflect.DeepEqual(page.Items, want) {
				t.Errorf("top = %+v, %v", page, err)
			}
		}
		if n := len(f.requests("/helix/games/top")); n != 1 {
			t.Errorf("%d requests for the same categories", n)
		}
		page, err := s.SearchCategories(t.Context(), "  che ", "a")
		query := f.requests("/helix/search/categories")[0]
		if err != nil || !reflect.DeepEqual(page.Items, want) || page.Cursor != "c" ||
			query.Get("query") != "che" || query.Get("after") != "a" {
			t.Errorf("search = %+v, %v, %v", page, err, query)
		}

		found, err := s.SearchChannels(t.Context(), "o", true, "")
		if err != nil || len(found.Items) != 2 || !found.Items[0].Live || found.Items[0].Started == 0 ||
			found.Items[0].Avatar == "" || found.Items[1].Avatar != "" || found.Items[1].Started != 0 ||
			found.Items[1].GameID != "" {
			t.Errorf("channels = %+v, %v", found, err)
		}
		if query := f.requests("/helix/search/channels")[0]; query.Get("live_only") != "true" {
			t.Errorf("query = %v", query)
		}
	})
}

func TestInvalidArgumentsAskNothing(t *testing.T) {
	signedIn(t, nil, func(t *testing.T, f *fakeTwitch, s *Service) {
		ctx, long := t.Context(), strings.Repeat("a", maxCursor+1)
		for name, call := range map[string]func() error{
			"cursor":       func() error { _, err := s.Streams(ctx, StreamFilter{}, long); return err },
			"category":     func() error { _, err := s.Streams(ctx, StreamFilter{CategoryID: "5&x=1"}, ""); return err },
			"language":     func() error { _, err := s.Streams(ctx, StreamFilter{Languages: []string{"FR"}}, ""); return err },
			"languages":    func() error { _, err := s.Streams(ctx, StreamFilter{Languages: make([]string, 101)}, ""); return err },
			"categories":   func() error { _, err := s.Categories(ctx, long); return err },
			"empty search": func() error { _, err := s.SearchCategories(ctx, "  ", ""); return err },
			"long search":  func() error { _, err := s.SearchChannels(ctx, strings.Repeat("é", 101), false, ""); return err },
			"bytes":        func() error { _, err := s.SearchChannels(ctx, "\xff", false, ""); return err },
			"login":        func() error { _, err := s.Channel(ctx, "../users"); return err },
			"followed":     func() error { _, err := s.FollowedChannels(ctx, long); return err },
			"videos":       func() error { _, err := s.Videos(ctx, "me", VideoAll, ""); return err },
			"kind":         func() error { _, err := s.Videos(ctx, "1", "clip", ""); return err },
			"clips":        func() error { _, err := s.Clips(ctx, "", ""); return err },
			"chat":         func() error { _, err := s.SendMessage(ctx, "one", "hi"); return err },
		} {
			if err := call(); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: %v", name, err)
			}
		}
		if len(f.asked) != 0 {
			t.Error("a request was made")
		}
	})
}

func TestValid(t *testing.T) {
	if !ValidLogin("a_1") || ValidLogin("A") || ValidLogin("") || ValidLogin(strings.Repeat("a", 26)) {
		t.Error("login")
	}
	if !ValidVideo("123") || ValidVideo("v123") || ValidVideo("") || !ValidClip("Ab-_9") || ValidClip("a&b") {
		t.Error("video or clip")
	}
}

func TestImage(t *testing.T) {
	for _, address := range []string{
		"http://static-cdn.jtvnw.net/a", "https://static-cdn.jtvnw.net.evil.example/a",
		"https://me@static-cdn.jtvnw.net/a", "https://static-cdn.jtvnw.net:8443/a", "//static-cdn.jtvnw.net/a",
		"https://vod-secure.twitch.tv/_404/404_processing_%{width}x%{height}.png", "",
	} {
		if got := image(address, 1, 1); got != "" {
			t.Errorf("%s gave %s", address, got)
		}
	}
	for _, host := range imageHosts {
		if image("https://"+host+"/a.jpg", 1, 1) == "" {
			t.Errorf("%s refused", host)
		}
	}
}

func TestChannel(t *testing.T) {
	live, followed := false, false
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/users": func(r *http.Request) reply {
			if r.URL.Query().Get("login") != "one" {
				return reply{body: `{"data":[]}`}
			}
			return reply{body: `{"data":[{"id":"1","login":"one","display_name":"One","broadcaster_type":"partner",
				"created_at":"2020-01-01T00:00:00Z","profile_image_url":"https://static-cdn.jtvnw.net/p.png",
				"offline_image_url":""}]}`}
		},
		"/helix/channels": always(`{"data":[{"broadcaster_id":"1","title":" Hi ","content_classification_labels":["Gambling"]}]}`),
		"/helix/streams": func(*http.Request) reply {
			if !live {
				return reply{body: `{"data":[]}`}
			}
			return reply{body: `{"data":[{"user_id":"1","user_login":"one"}]}`}
		},
		"/helix/channels/followed": func(*http.Request) reply {
			if !followed {
				return reply{body: `{"data":[],"total":3}`}
			}
			return reply{body: `{"data":[{"broadcaster_id":"1","followed_at":"2021-01-01T00:00:00Z"}]}`}
		},
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		channel, err := s.Channel(t.Context(), "one")
		if err != nil || channel.Live != nil || channel.Followed || channel.FollowedAt != 0 || channel.Title != "Hi" ||
			channel.Avatar == "" || channel.OfflineImage != "" || channel.Created == 0 || !channel.Mature {
			t.Errorf("channel = %+v, %v", channel, err)
		}
		if query := f.requests("/helix/channels/followed")[0]; query.Get("user_id") != "42" || query.Get("broadcaster_id") != "1" {
			t.Errorf("query = %v", query)
		}
		f.set(func() { live, followed = true, true })
		channel, err = s.Channel(t.Context(), "one")
		if err != nil || channel.Live == nil || !channel.Live.Mature || !channel.Followed || channel.FollowedAt == 0 {
			t.Errorf("channel = %+v, %v", channel, err)
		}
		if _, err := s.Channel(t.Context(), "nobody"); !errors.Is(err, ErrNotFound) {
			t.Errorf("unknown login: %v", err)
		}
	})
}

func TestFollowedChannels(t *testing.T) {
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/channels/followed": always(`{"total":7,"pagination":{"cursor":"c"},"data":[
			{"broadcaster_id":"1","broadcaster_login":"one","followed_at":"2021-01-01T00:00:00Z"},
			{"broadcaster_id":"2","broadcaster_login":"two"},
			{"broadcaster_id":"3","broadcaster_login":"-"}]}`),
		"/helix/users":   always(`{"data":[{"id":"2","profile_image_url":"https://static-cdn.jtvnw.net/2.png"}]}`),
		"/helix/streams": always(`{"data":[{"user_id":"1","user_login":"one"}]}`),
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		page, err := s.FollowedChannels(t.Context(), "")
		if err != nil || page.Total != 7 || page.Cursor != "c" || len(page.Items) != 2 {
			t.Fatalf("page = %+v, %v", page, err)
		}
		if one, two := page.Items[0], page.Items[1]; one.Live == nil || one.Avatar != "" || two.Live != nil ||
			two.Avatar != "https://static-cdn.jtvnw.net/2.png" {
			t.Errorf("items = %+v", page.Items)
		}
		if ids := f.requests("/helix/users")[0]["id"]; !slices.Equal(ids, []string{"1", "2"}) {
			t.Errorf("ids = %v", ids)
		}
		// The list is worth showing without its details.
		f.set(func() { f.answers["/helix/users"] = refusal(500, "oops") })
		if page, err = s.FollowedChannels(t.Context(), ""); err != nil || len(page.Items) != 2 {
			t.Errorf("without avatars = %+v, %v", page, err)
		}
	})
}

func TestVideosAndClips(t *testing.T) {
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/videos": always(`{"data":[
			{"id":"9","type":"archive","duration":"1h2m3s","created_at":"2026-01-01T00:00:00Z","published_at":"2026-01-02T00:00:00Z",
			 "thumbnail_url":"https://static-cdn.jtvnw.net/v-%{width}x%{height}.jpg"},
			{"id":"8","duration":"soon","created_at":"2026-01-01T00:00:00Z","published_at":""},
			{"id":"v7"}],"pagination":{"cursor":"c"}}`),
		"/helix/clips": always(`{"data":[{"id":"Good-clip_1","duration":29.6,"created_at":"2026-01-01T00:00:00Z","creator_name":"x",
			"thumbnail_url":"https://clips-media-assets2.twitch.tv/c.jpg"},{"id":"bad id"}]}`),
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		videos, err := s.Videos(t.Context(), "1", VideoArchive, "")
		day := func(d int) int64 { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC).UnixMilli() }
		if err != nil || videos.Cursor != "c" || len(videos.Items) != 2 {
			t.Fatalf("videos = %+v, %v", videos, err)
		}
		if a, b := videos.Items[0], videos.Items[1]; a.Seconds != 3723 || a.Published != day(2) ||
			a.Thumbnail != "https://static-cdn.jtvnw.net/v-320x180.jpg" || b.Seconds != 0 || b.Published != day(1) {
			t.Errorf("videos = %+v", videos.Items)
		}
		if _, err := s.Videos(t.Context(), "1", VideoAll, ""); err != nil {
			t.Error(err)
		}
		if queries := f.requests("/helix/videos"); queries[0].Get("type") != "archive" ||
			queries[0].Get("user_id") != "1" || queries[1].Has("type") {
			t.Errorf("queries = %v", queries)
		}
		clips, err := s.Clips(t.Context(), "1", "")
		if err != nil || len(clips.Items) != 1 || clips.Items[0].Seconds != 30 || clips.Items[0].Created != day(1) ||
			clips.Items[0].Thumbnail == "" || f.requests("/helix/clips")[0].Get("broadcaster_id") != "1" {
			t.Errorf("clips = %+v, %v", clips, err)
		}
	})
}

func TestBadAnswers(t *testing.T) {
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/videos": always(`<html>`),
		"/helix/clips":  always(`{"data":[],"x":"` + strings.Repeat("a", maxBody) + `"}`),
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		if _, err := s.Videos(t.Context(), "1", VideoAll, ""); err == nil || !strings.Contains(err.Error(), "unreadable") {
			t.Errorf("not JSON: %v", err)
		}
		if _, err := s.Clips(t.Context(), "1", ""); err == nil || !strings.Contains(err.Error(), "oversized") {
			t.Errorf("too large: %v", err)
		}
		f.set(func() { f.down = true })
		_, err := s.SearchChannels(t.Context(), "secretword", false, "")
		if err == nil || strings.Contains(err.Error(), "secretword") || strings.Contains(err.Error(), "access0") {
			t.Errorf("error = %v", err)
		}
	})
}

func TestChat(t *testing.T) {
	var sent map[string]string
	answer := `{"data":[{"message_id":"m","is_sent":true}]}`
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/chat/messages": func(r *http.Request) reply {
			body, _ := io.ReadAll(r.Body)
			sent = nil
			_ = json.Unmarshal(body, &sent)
			return reply{body: answer}
		},
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		if account, ok := s.Account(); !ok || account != (Account{ID: "42", Login: "me", CanChat: true}) {
			t.Errorf("account = %+v", account)
		}
		got, err := s.SendMessage(t.Context(), "1", " hi\nthere\xff ")
		want := map[string]string{"broadcaster_id": "1", "sender_id": "42", "message": "hi there"}
		if err != nil || got != (SentMessage{ID: "m", Sent: true}) || !reflect.DeepEqual(sent, want) {
			t.Errorf("sent %v: %+v, %v", sent, got, err)
		}
		f.set(func() {
			answer = `{"data":[{"message_id":"","is_sent":false,"drop_reason":{"code":"slow_mode","message":"Wait."}}]}`
		})
		got, err = s.SendMessage(t.Context(), "1", "hi")
		if err != nil || got != (SentMessage{Reason: "slow_mode", Detail: "Wait."}) {
			t.Errorf("dropped = %+v, %v", got, err)
		}
		f.set(func() { f.answers["/helix/chat/messages"] = refusal(403, "no") })
		if got, err = s.SendMessage(t.Context(), "1", "hi"); err != nil || got != (SentMessage{Reason: "forbidden"}) {
			t.Errorf("forbidden = %+v, %v", got, err)
		}
		f.set(func() { f.answers["/helix/chat/messages"] = refusal(422, "too large") })
		if _, err = s.SendMessage(t.Context(), "1", "hi"); !errors.Is(err, ErrMessageTooLong) {
			t.Errorf("422: %v", err)
		}
		before := len(f.asked)
		if _, err = s.SendMessage(t.Context(), "1", strings.Repeat("é", MaxMessage+1)); !errors.Is(err, ErrMessageTooLong) {
			t.Errorf("long: %v", err)
		}
		if _, err = s.SendMessage(t.Context(), "1", " \n "); !errors.Is(err, ErrMessageEmpty) {
			t.Errorf("empty: %v", err)
		}
		if len(f.asked) != before {
			t.Error("a refused message was sent")
		}
	})
}

func TestOldSessionCannotChat(t *testing.T) {
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/videos":        always(`{"data":[]}`),
		"/helix/chat/messages": always(`{}`),
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		f.set(func() { f.scopes = []string{followsScope} })
		f.pass(validateInterval)
		expect(t, s, source.StatusReady)
		if account, ok := s.Account(); !ok || account.CanChat {
			t.Errorf("account = %+v", account)
		}
		if _, err := s.Videos(t.Context(), "1", VideoAll, ""); err != nil {
			t.Error(err)
		}
		if _, err := s.SendMessage(t.Context(), "1", "hi"); !errors.Is(err, ErrChatNotGranted) {
			t.Errorf("chat: %v", err)
		}
		if len(f.requests("/helix/chat/messages")) != 0 {
			t.Error("a message was sent")
		}
	})
}

func TestExpiredTokenIsRenewedOnce(t *testing.T) {
	signedIn(t, map[string]func(*http.Request) reply{"/helix/videos": always(`{"data":[]}`)},
		func(t *testing.T, f *fakeTwitch, s *Service) {
			f.set(func() { f.access, f.slow = "expired by Twitch", time.Second })
			results := make(chan error)
			for range 5 {
				go func() {
					_, err := s.Videos(context.Background(), "1", VideoAll, "")
					results <- err
				}()
			}
			s.Refresh() // and the polling, at the same time
			for range 5 {
				if err := <-results; err != nil {
					t.Error(err)
				}
			}
			f.pass(10 * time.Second)
			expect(t, s, source.StatusReady)
			f.set(func() {
				if f.refreshes != 1 {
					t.Errorf("renewed %d times", f.refreshes)
				}
			})
		})
}

func TestSignOutDuringCall(t *testing.T) {
	signedIn(t, nil, func(t *testing.T, f *fakeTwitch, s *Service) {
		f.set(func() { f.hang = "/helix/videos" })
		result := make(chan error)
		go func() {
			_, err := s.Videos(context.Background(), "1", VideoAll, "")
			result <- err
		}()
		synctest.Wait()
		s.SignOut()
		if err := <-result; !errors.Is(err, source.ErrSignedOut) {
			t.Errorf("error = %v", err)
		}
		if _, ok := s.Account(); ok {
			t.Error("still an account")
		}
		synctest.Wait()
	})
}

func TestRateLimit(t *testing.T) {
	limited := true
	signedIn(t, map[string]func(*http.Request) reply{
		"/helix/videos": func(*http.Request) reply {
			if !limited {
				return reply{body: `{"data":[]}`}
			}
			now := time.Now()
			return reply{status: 429, body: `{"message":"Too Many Requests"}`, header: http.Header{
				"Date":                {now.UTC().Format(http.TimeFormat)},
				"Ratelimit-Remaining": {"0"},
				"Ratelimit-Reset":     {strconv.FormatInt(now.Unix()+30, 10)},
			}}
		},
	}, func(t *testing.T, f *fakeTwitch, s *Service) {
		ask := func() error { _, err := s.Videos(t.Context(), "1", VideoAll, ""); return err }
		var rate *RateLimitError
		if err := ask(); !errors.As(err, &rate) || rate.Wait < 29*time.Second || rate.Wait > 30*time.Second {
			t.Fatalf("error = %v", err)
		}
		f.set(func() { limited = false })
		f.pass(20 * time.Second)
		if err := ask(); !errors.As(err, &rate) || len(f.requests("/helix/videos")) != 1 {
			t.Errorf("asked again too early: %v", err)
		}
		f.pass(10 * time.Second)
		if err := ask(); err != nil {
			t.Error(err)
		}
	})
}
