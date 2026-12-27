package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/mpv"
	"tivilauncher/internal/video"
)

// fakeEngine writes down what it is asked.
type fakeEngine struct {
	told     func(mpv.Event)
	entry    int
	position float64
	did      []string
	done     chan struct{}
	refuses  error
}

func (f *fakeEngine) note(words ...any) {
	f.did = append(f.did, strings.TrimSpace(fmt.Sprintln(words...)))
}

func (f *fakeEngine) Open(path string, start float64, subtitles bool) (int, error) {
	f.entry++
	f.note("open", filepath.Base(path), start, subtitles)
	return f.entry, f.refuses
}

func (f *fakeEngine) Command(words ...any) (json.RawMessage, error) {
	f.note(words...)
	return nil, nil
}

func (f *fakeEngine) Get(name string, value any) error {
	switch v := value.(type) {
	case *float64:
		*v = 1
		if name == "time-pos" {
			*v = f.position
		}
	case *bool:
		*v = false
	}
	return nil
}

func (f *fakeEngine) Set(name string, value any) error { f.note(name, value); return nil }
func (f *fakeEngine) Observe(...string) error          { return nil }
func (f *fakeEngine) Done() <-chan struct{}            { return f.done }
func (f *fakeEngine) Close()                           { f.note("close") }

// bench is a player that the test makes work, in a folder of three episodes.
type bench struct {
	*player
	t       *testing.T
	dir     string
	engines []*fakeEngine
	refuses error // of the next engine
}

func newBench(t *testing.T) *bench {
	b := &bench{t: t, dir: t.TempDir()}
	for _, name := range []string{"Show.S01E01.mkv", "Show.S01E02.mkv", "Show.S01E10.mkv"} {
		if err := os.WriteFile(b.file(name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b.player = newPlayer(slog.New(slog.DiscardHandler), video.OpenPlaces(b.file("resume.json")), b.file("playing.json"), b.file("settings.json"))
	b.tell = func() error { return nil }
	b.start = func(told func(mpv.Event)) (engine, error) {
		if b.refuses != nil {
			return nil, b.refuses
		}
		f := &fakeEngine{told: told, done: make(chan struct{})}
		b.engines = append(b.engines, f)
		return f, nil
	}
	return b
}

func (b *bench) file(name string) string { return filepath.Join(b.dir, name) }

func (b *bench) last() *fakeEngine { return b.engines[len(b.engines)-1] }

// work does what was posted.
func (b *bench) work() {
	for {
		select {
		case f := <-b.player.work:
			f()
		default:
			return
		}
	}
}

func (b *bench) say(name, data string) {
	b.last().told(mpv.Event{Event: "property-change", Name: name, Data: json.RawMessage(data)})
	b.work()
}

func (b *bench) event(name string) {
	b.last().told(mpv.Event{Event: name, Entry: b.last().entry})
	b.work()
}

// open plays an episode until something of it shows.
func (b *bench) open(name string) {
	b.do(video.Order{Path: b.file(name)})
	b.shows()
}

func (b *bench) shows() {
	b.event("start-file")
	b.say("duration", "3000")
	b.say("track-list", `[{"id":1,"type":"video","selected":true,"codec":"hevc"},
		{"id":1,"type":"audio","selected":true,"lang":"eng","codec":"eac3","demux-channel-count":6},{"id":2,"type":"audio","lang":"fre"},
		{"id":1,"type":"sub","lang":"fre","forced":true},{"id":2,"type":"sub","external":true,"lang":"fr","title":"Show.S01E01.fr.srt"},{"id":3,"type":"sub"}]`)
	b.event("file-loaded")
	b.event("playback-restart")
	b.last().did = nil
}

func (b *bench) did(want ...string) {
	b.t.Helper()
	if got := b.last().did; strings.Join(got, "|") != strings.Join(want, "|") {
		b.t.Errorf("did %q, not %q", got, want)
	}
	b.last().did = nil
}

func TestOpen(t *testing.T) {
	b := newBench(t)
	b.do(video.Order{Path: b.file("Show.S01E02.mkv")})
	if v, _ := b.state(); !v.Loading || v.Title != "Show S01E02" || !v.Previous || !v.Next || v.NextTitle != "Show S01E10" {
		t.Errorf("before it plays: %+v", v)
	}
	b.say("duration", "12") // of what played before
	b.shows()
	b.say("video-params", `{"w":3840,"h":1600,"gamma":"pq"}`)
	b.say("hwdec-current", `"d3d11va"`)
	b.say("chapter-list", `[{"title":"One","time":0},{"time":60.5}]`)
	v, _ := b.state()
	if v.Loading || v.Duration != 3000 || v.Audio != 1 || v.Subtitle != 0 || len(v.Audios) != 2 || v.Audios[0].Channels != 6 {
		t.Errorf("playing: %+v", v)
	}
	if v.Picture != (Picture{3840, 1600, true, "hevc", true}) || len(v.Chapters) != 2 || v.Chapters[1].Time != 60.5 {
		t.Errorf("%+v, %+v", v.Picture, v.Chapters)
	}
	if v.Subtitles[1].Title != "" {
		t.Error("the name of a file as a title")
	}
	data, err := json.Marshal(v)
	if err != nil || strings.Contains(string(data), "path") || strings.Contains(string(data), ".mkv") {
		t.Errorf("the page is told where the file is: %s", data)
	}
	if p, ok := video.ReadPlaying(b.dir); ok || p.Path != "" {
		t.Error("another file")
	}
	var told video.Playing
	data, _ = os.ReadFile(b.file("playing.json"))
	if err := json.Unmarshal(data, &told); err != nil || told.Path != b.file("Show.S01E02.mkv") || told.Loading {
		t.Errorf("the launcher reads %s", data)
	}
}

func TestOnlyNewsIsTold(t *testing.T) {
	b := newBench(t)
	b.open("Show.S01E01.mkv")
	v, _ := b.state()
	b.last().position = b.view.Now(time.Now())
	b.look()
	b.say("pause", "false")
	if now, _ := b.state(); now.Serial != v.Serial {
		t.Error("told that time passes")
	}
	b.last().position = 50
	b.look()
	if now, _ := b.state(); now.Serial != v.Serial+1 || now.Position < 50 {
		t.Errorf("the picture jumped: %+v", now.Playing)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if _, ok := b.after(ctx, v.Serial+1); ok {
		t.Error("news without any")
	}
	if got, ok := b.after(t.Context(), v.Serial); !ok || got.Serial != v.Serial+1 {
		t.Error("late news is lost")
	}
}

func TestOrders(t *testing.T) {
	b := newBench(t)
	b.open("Show.S01E01.mkv")
	b.last().position = 100
	order := func(do video.Do, value float64) { b.do(video.Order{Do: do, Value: value}) }
	order(video.Toggle, 0)
	b.did("pause true")
	b.say("pause", "true")
	order(video.Toggle, 0)
	b.did("pause false")
	order(video.Skip, -300)
	b.did("seek 0 absolute+exact")
	order(video.Skip, 5000)
	b.did("seek 2998 absolute+exact")
	order(video.Speed, 1.5)
	b.did("speed 1.5")
	order(video.Audio, 9)
	b.did()
	order(video.Subtitle, 3) // which has no language to remember
	b.did("sid 3")
	order(video.Audio, 2)
	b.did("aid 2", "alang fre", "slang", "subs-with-matching-audio forced")
	order(video.Subtitle, 2)
	b.did("sid 2", "alang fre", "slang fr", "subs-with-matching-audio yes")
	order(video.Subtitle, 0)
	b.did("sid no", "alang fre", "slang", "subs-with-matching-audio forced")
	order(video.Next, 0)
	b.did("open Show.S01E02.mkv 0 false")
}

func TestEnd(t *testing.T) {
	b := newBench(t)
	b.open("Show.S01E10.mkv")
	b.say("eof-reached", "true")
	b.say("pause", "true")
	if v, _ := b.state(); !v.Ended || v.Position != 3000 || v.Next {
		t.Errorf("%+v", v)
	}
	b.do(video.Order{Do: video.Next})
	b.did() // there is none
	b.do(video.Order{Do: video.Play})
	b.did("seek 0 absolute+exact", "pause false")
}

func TestResume(t *testing.T) {
	b := newBench(t)
	b.open("Show.S01E01.mkv")
	b.last().position = 1200
	b.do(video.Order{Do: video.Next})
	b.shows()
	b.do(video.Order{Do: video.Previous})
	b.did("open Show.S01E01.mkv 1200 true")
	if v, _ := b.state(); v.Resumed != 1200 || v.Position != 1200 {
		t.Errorf("%+v", v)
	}
	b.do(video.Order{Path: b.file("Show.S01E01.mkv"), Restart: true}) // before it even showed
	b.did("open Show.S01E01.mkv 0 true")
	b.shows()
	b.last().position = 700
	b.end()
	if got := video.OpenPlaces(b.file("resume.json")).Of(b.file("Show.S01E01.mkv")); got != 700 {
		t.Errorf("stopped at %v", got)
	}
	if _, err := os.Stat(b.file("playing.json")); err == nil {
		t.Error("still says that it plays")
	}
}

func TestProblems(t *testing.T) {
	b := newBench(t)
	problem := func(want string) {
		t.Helper()
		if v, _ := b.state(); v.Error != want || v.Loading != (want == "") {
			t.Errorf("%q, loading %v, not %q", v.Error, v.Loading, want)
		}
	}
	b.do(video.Order{Path: b.file("gone.mkv")})
	problem(problemMissing)

	b.refuses = errors.New("no")
	b.do(video.Order{Path: b.file("Show.S01E01.mkv")})
	problem(problemEngine)
	b.do(video.Order{Do: video.Pause})
	problem(problemEngine)
	b.refuses = nil
	b.do(video.Order{Do: video.Play})
	problem("")

	b.last().told(mpv.Event{Event: "end-file", Reason: "error", Entry: b.last().entry - 1})
	b.work()
	problem("")
	b.last().told(mpv.Event{Event: "end-file", Reason: "error", Entry: b.last().entry})
	b.work()
	problem(problemUnreadable)
	b.say("pause", "true")
	problem(problemUnreadable)
	b.do(video.Order{Do: video.Next})
	problem("")
}

func TestCrash(t *testing.T) {
	b := newBench(t)
	b.open("Show.S01E01.mkv")
	b.last().position = 500
	b.look()
	b.say("pause", "true")
	b.died()
	if len(b.engines) != 2 {
		t.Fatal("not started again")
	}
	if did := strings.Join(b.last().did, "|"); !strings.Contains(did, "open Show.S01E01.mkv 500") || !strings.HasSuffix(did, "pause true") {
		t.Errorf("started again with %s", did)
	}
	if v, _ := b.state(); !v.Next {
		t.Error("forgot the next one")
	}
	b.died()
	if v, _ := b.state(); v.Error != problemEngine || len(b.engines) != 2 {
		t.Errorf("%q after %d engines", v.Error, len(b.engines))
	}
	b.do(video.Order{Do: video.Play})
	if len(b.engines) != 3 {
		t.Error("not tried again")
	}
}

func TestChoices(t *testing.T) {
	b := newBench(t)
	b.open("Show.S01E01.mkv")
	b.choice(video.Settings{AudioLanguage: "old", SubtitleSize: 150, Fit: video.FitFill, Passthrough: true, SubtitleDelay: 0.5, AudioDelay: -0.1})
	b.did("audio-spdif "+receiverCodecs, "panscan 1", "sub-scale 1.5", "audio-delay -0.1", "sub-delay 0.5")
	if _, s := b.state(); s.AudioLanguage != "" || s.SubtitleDelay != 0.5 {
		t.Errorf("%+v", s)
	}
	b.cover(0.25, false)
	b.cover(1, true)
	b.did("sub-pos 75", "sub-align-x center", "sub-pos 30", "sub-align-x left")
	b.do(video.Order{Do: video.Next})
	if _, s := b.state(); s.SubtitleDelay != 0 || s.AudioDelay != 0 || s.SubtitleSize != 150 {
		t.Errorf("for the next one: %+v", s)
	}
}
