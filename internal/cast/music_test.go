package cast

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type heard struct {
	*Player
	t    *testing.T
	at   time.Time
	told int
	sent []string
	fail error
}

func newHeard(t *testing.T) *heard {
	h := &heard{t: t, at: time.UnixMilli(1_000_000)}
	h.Player = NewPlayer(filepath.Join(t.TempDir(), "uxplay.exe"), func() { h.told++ })
	h.now = func() time.Time { return h.at }
	h.send = func(_ context.Context, _ remoteKey, command string) error {
		h.sent = append(h.sent, command)
		return h.fail
	}
	return h
}

func (h *heard) write(name, text string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.dir, name), []byte(text), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

// looks twice: a file that has just changed waits for the next look.
func (h *heard) looks() Music {
	h.look()
	h.look()
	if m := h.Music(); m != nil {
		return *m
	}
	return Music{}
}

const (
	audioLine = "ct=2 spf=352 usingScreen=0 isMedia=1  audioFormat=0x40000"
	videoLine = "ct=8 spf=480 usingScreen=1 isMedia=1  audioFormat=0x1000000"
	keyText   = "5B1907B7D13596A0\n953494561\n"
)

var jpeg = "\xff\xd8\xff\xe0" + strings.Repeat("x", 200)

func TestMusic(t *testing.T) {
	h := newHeard(t)
	h.write(textFile, "Title: Old\n\x00")
	h.Line(videoLine)
	h.Line("audio progress (min:sec):   0:01; remaining:   1:00; track length 1:01")
	if h.looks(); h.Music() != nil || h.told != 0 {
		t.Fatal("the sound of a picture is not music")
	}
	h.write(remoteFile, keyText)
	h.write(textFile, "no data\n\x00")
	h.write(coverFile, "\x89PNG\r\n\x1a\n"+strings.Repeat("x", 87))
	h.Line(audioLine)
	if m := h.looks(); !m.Playing || !m.Remote || m.Title != "" || m.Cover != "" {
		t.Errorf("started: %+v", m)
	}
	h.write(textFile, "Album: Record\nArtist: A: B\nTitle: Song\n\x00")
	h.write(coverFile, jpeg)
	m := h.looks()
	if m.Title != "Song" || m.Artist != "A: B" || m.Album != "Record" || !strings.HasPrefix(m.Cover, coverPrefix) {
		t.Errorf("titles: %+v", m)
	}

	h.Line("audio progress (min:sec):   1:05; remaining:   2:36; track length 3:41")
	if m = *h.Music(); m.Position != 65_000 || m.Length != 221_000 || m.At != h.at.UnixMilli() {
		t.Errorf("progress: %+v", m)
	}
	told := h.told
	h.at = h.at.Add(time.Second)
	h.Line("audio progress (min:sec):   1:06; remaining:   2:35; track length 3:41")
	if h.looks(); h.told != told {
		t.Error("told although nothing has changed")
	}
	h.Line("audio progress (min:sec):   2:00; remaining:   1:41; track length 3:41")
	if m = *h.Music(); m.Position != 120_000 {
		t.Errorf("moved: %+v", m)
	}
	h.at = h.at.Add(silence + time.Millisecond)
	if m = h.looks(); m.Playing || m.Position != 120_000 {
		t.Errorf("silent: %+v", m)
	}
	h.Line("audio progress (min:sec):   2:01; remaining:   1:40; track length 3:41")
	if !h.Music().Playing {
		t.Error("still paused")
	}
	h.at = h.at.Add(2 * time.Second)
	h.write(textFile, "Title: Live\n\x00") // which has no progress
	h.looks()
	h.at = h.at.Add(time.Hour)
	if m = h.looks(); m.Title != "Live" || !m.Playing || m.Length != 0 {
		t.Errorf("a radio: %+v", m)
	}

	if err := os.Remove(filepath.Join(h.dir, remoteFile)); err != nil {
		t.Fatal(err)
	}
	if h.look(); h.Music() == nil {
		t.Error("gone at once")
	}
	if h.look(); h.Music() != nil {
		t.Error("the device has gone")
	}
}

func TestMusicWithoutRemote(t *testing.T) {
	h := newHeard(t)
	h.Line(audioLine)
	if m := h.looks(); !m.Playing || m.Remote {
		t.Errorf("%+v", m)
	}
	if err := h.Press(t.Context(), PressPlay); !errors.Is(err, errNoRemote) {
		t.Error(err)
	}
	h.at = h.at.Add(abandoned + time.Second)
	if h.looks(); h.Music() != nil {
		t.Error("never ends")
	}
	h.Line(audioLine)
	h.Line(videoLine)
	if h.Music() != nil {
		t.Error("it shows a picture now")
	}
	h.write(remoteFile, keyText)
	h.Line(audioLine)
	h.Line("Initialized server socket(s)")
	if _, err := os.Stat(filepath.Join(h.dir, remoteFile)); h.Music() != nil || !os.IsNotExist(err) {
		t.Error("UxPlay has started again")
	}
}

func TestPress(t *testing.T) {
	h := newHeard(t)
	h.write(remoteFile, keyText)
	h.Line(audioLine)
	h.looks()
	h.Line("audio progress (min:sec):   1:00; remaining:   1:00; track length 2:00")
	h.at = h.at.Add(time.Second)
	for _, button := range []string{PressNext, PressPrevious, PressPlay} {
		if err := h.Press(t.Context(), button); err != nil {
			t.Error(err)
		}
	}
	if got := strings.Join(h.sent, " "); got != "nextitem previtem playpause" {
		t.Error(got)
	}
	// What was on its way still comes.
	h.Line("audio progress (min:sec):   1:01; remaining:   0:59; track length 2:00")
	if m := h.looks(); m.Playing || m.Position != 61_000 {
		t.Errorf("%+v", m)
	}
	if h.Press(t.Context(), "eject") == nil {
		t.Error("an unknown button")
	}
	h.fail = errNotFound
	if h.Press(t.Context(), PressPlay) == nil || h.Music().Playing {
		t.Error("it did not obey")
	}
}

func TestCover(t *testing.T) {
	h := newHeard(t)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.Handler(next).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return w
	}
	h.write(coverFile, jpeg)
	h.Line(audioLine)
	cover := h.looks().Cover
	if w := get(cover); w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" || w.Body.String() != jpeg {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	if w := get(coverPrefix + "other"); w.Code != http.StatusNotFound {
		t.Error(w.Code)
	}
	if w := get("/index.html"); w.Code != http.StatusTeapot {
		t.Error(w.Code)
	}
	h.write(coverFile, "<svg>"+strings.Repeat(" ", 200))
	if m := h.looks(); m.Cover != "" {
		t.Error("not a picture of music")
	}
	if w := get(cover); w.Code != http.StatusNotFound {
		t.Error(w.Code)
	}
}

func TestLinesWrittenOver(t *testing.T) {
	r := New(slog.New(slog.DiscardHandler), func(State) {})
	var lines []string
	r.Set(&Program{Parse: func(line string) (State, bool) {
		if line != "" {
			lines = append(lines, line)
		}
		return State{}, false
	}})
	r.read(strings.NewReader(strings.Repeat("progress\r", longestLine/4) + "Begin\r\nend"))
	if n := len(lines); n != longestLine/4+2 || lines[n-2] != "Begin" || lines[n-1] != "end" {
		t.Errorf("%d lines", n)
	}
}
