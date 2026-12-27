package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/module"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/video"
)

const hiddenFile = `C:\Films\a-private-name.mkv`

// videoLauncher has an engine that the test drives, and writes down the orders.
func videoLauncher(t *testing.T) (*Launcher, chan error, func() string) {
	l := testLauncher(t)
	result := make(chan error)
	var mu sync.Mutex
	var told []string
	l.videos.installed = func() bool { return false }
	l.videos.install = func(ctx context.Context, progress func(done, total int64)) error {
		progress(1, 4)
		select {
		case err := <-result:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	l.videos.tell = func(args ...string) error {
		mu.Lock()
		defer mu.Unlock()
		told = append(told, strings.Join(args, " "))
		return nil
	}
	return l, result, func() string {
		mu.Lock()
		defer mu.Unlock()
		all := strings.Join(told, ", ")
		told = nil
		return all
	}
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("still not %s", what)
		}
	}
}

func TestTheFirstVideoDownloadsTheEngine(t *testing.T) {
	l, result, _ := videoLauncher(t)
	state := func() EngineState { return l.Snapshot().VideoEngine }
	if err := l.PlayFile("relative.mkv", false); err == nil || state().Status != "" {
		t.Errorf("a relative path: %v", err)
	}
	if err := l.PlayFile(hiddenFile, false); err != nil || state() != (EngineState{Status: engineAsk}) {
		t.Fatalf("%v, %+v", err, state())
	}
	if data, _ := json.Marshal(l.Snapshot()); strings.Contains(string(data), "private-name") {
		t.Error("the snapshot tells the path")
	}
	for _, test := range []struct {
		err     error
		problem string
	}{
		{&net.DNSError{}, problemOffline},
		{windows.ERROR_DISK_FULL, problemDisk},
		{errors.New("another file"), problemOther},
	} {
		l.InstallVideoEngine()
		eventually(t, "downloading", func() bool { return state() == EngineState{Status: engineDownloading, Percent: 25} })
		l.InstallVideoEngine() // once is enough
		result <- test.err
		eventually(t, test.problem, func() bool { return state() == EngineState{Status: engineFailed, Problem: test.problem} })
	}
	l.InstallVideoEngine()
	result <- nil
	eventually(t, "installed", func() bool { return state() == EngineState{} })
}

func TestTheDownloadIsGivenUp(t *testing.T) {
	for name, giveUp := range map[string]func(*Launcher){
		"Annuler": (*Launcher).CancelVideoEngine,
		"Home":    (*Launcher).goHome,
		"Home held": func(l *Launcher) {
			l.arrange(func(s *stage.Stage) { s.Full("a") })
			l.holdHome()
		},
	} {
		l, _, _ := videoLauncher(t)
		if err := l.PlayFile(hiddenFile, false); err != nil {
			t.Fatal(err)
		}
		l.InstallVideoEngine()
		giveUp(l)
		time.Sleep(20 * time.Millisecond) // for the download to end
		if got := l.Snapshot().VideoEngine; got != (EngineState{}) {
			t.Errorf("%s: %+v", name, got)
		}
		l.InstallVideoEngine() // nothing asks for it any more
		if got := l.Snapshot().VideoEngine; got != (EngineState{}) {
			t.Errorf("%s: started again: %+v", name, got)
		}
	}
}

func TestTheVideoThatPlays(t *testing.T) {
	l, _, told := videoLauncher(t)
	if err := l.Video("pause", 0); !errors.Is(err, errNotOpen) {
		t.Errorf("closed: %v", err)
	}
	l.arrange(func(s *stage.Stage) { s.Full(videoID) })
	for _, bad := range []struct {
		do    string
		value float64
	}{{"", 0}, {"format", 0}, {"speed", 3}} {
		if err := l.Video(bad.do, bad.value); err == nil {
			t.Errorf("%q %v accepted", bad.do, bad.value)
		}
	}
	if n := l.pauseApp(videoID); n != 0 || told() != "" {
		t.Errorf("paused what says nothing: %d", n)
	}

	l.keepVideo(video.Playing{Path: hiddenFile, Title: "Dune", Position: 30, At: time.Now(), Duration: 120, Paused: true, Speed: 1}, true)
	view := l.Snapshot()
	if view.Video == nil || view.Video.Title != "Dune" || view.Video.App != videoID || view.Video.Position != 30 {
		t.Fatalf("video = %+v", view.Video)
	}
	open := view.Stage.Open[0]
	if open.Name != "Dune" || open.Icon != "video" || open.Progress != 0.25 {
		t.Errorf("open = %+v", open)
	}
	data, _ := json.Marshal(l.phoneShow(""))
	if !strings.Contains(string(data), `"video":{"title":"Dune"`) || strings.Contains(string(data), "private-name") || strings.Contains(string(data), `"path"`) {
		t.Errorf("the phone gets %s", data)
	}
	if n := l.pauseApp(videoID); n != 0 || told() != "" {
		t.Errorf("paused what is paused: %d", n)
	}

	l.keepVideo(video.Playing{Path: hiddenFile, Speed: 1}, true)
	if n := l.pauseApp(videoID); n != 1 || told() != "--do=pause" {
		t.Errorf("not paused: %d", n)
	}
	(&windowHands{l: l}).resume(videoID)
	if _, err := l.phoneDo(context.Background(), "video", json.RawMessage(`{"do":"skip","value":-10}`)); err != nil {
		t.Error(err)
	}
	if got := told(); got != "--do=play, --do=skip --value=-10" {
		t.Errorf("told %q", got)
	}
	if name := l.Snapshot().Stage.Open[0].Name; name != "Vidéo" {
		t.Errorf("without a title: %q", name)
	}

	l.appClosed(videoID, false)
	if view := l.Snapshot(); view.Video != nil || len(view.Stage.Open) != 0 {
		t.Errorf("closed: %+v", view.Video)
	}
	l.keepVideo(video.Playing{Path: hiddenFile}, false)
	if l.Snapshot().Video != nil {
		t.Error("what a player that ended left is shown")
	}
}

func TestBackLeavesTheVideoInTheCorner(t *testing.T) {
	for _, from := range []string{screenHome, screenPhotos} {
		l, _, _ := videoLauncher(t)
		l.videos.from = from
		l.leaveVideo() // there is no video
		l.arrange(func(s *stage.Stage) { s.Full("a") })
		l.arrange(func(s *stage.Stage) { s.Full(videoID) })
		l.leaveVideo()
		view := l.Snapshot()
		if view.Screen != from || view.Stage.Layer != stage.Page || view.Twitch.Adding {
			t.Errorf("from %q: screen %q, layer %q", from, view.Screen, view.Stage.Layer)
		}
		if first := view.Stage.Open[0]; first.ID != videoID || first.Mode != stage.Corner || !first.Heard {
			t.Errorf("from %q: %+v", from, view.Stage.Open)
		}
	}
}

// The path is checked before anything, and where the video was chosen is remembered.
func TestPlayFileRemembersTheScreen(t *testing.T) {
	l, _, _ := videoLauncher(t)
	l.videos.installed = func() bool { return true }
	l.setScreen(screenPhotos)
	if err := l.PlayFile(hiddenFile, true); err != nil {
		t.Fatal(err)
	}
	if l.videos.from != screenPhotos || l.videos.wanted != (video.Order{Path: hiddenFile, Restart: true}) {
		t.Errorf("from %q, %+v", l.videos.from, l.videos.wanted)
	}
	l.apps.Close(videoID) // it has no program here
}

// watched is a module that lets the phones play one file.
type watched struct{ module.Service }

func (watched) State() any { return nil }

func (watched) Watchable(_ context.Context, path string) (string, error) {
	if path != hiddenFile {
		return "denied", nil
	}
	return "", nil
}

// The TV asks before the download, even when it was showing something else.
func TestAPhonePlaysAFile(t *testing.T) {
	l, _, _ := videoLauncher(t)
	l.modules = []running{{module.Module{ID: "files", Phone: []string{"x"}}, watched{}}}
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	do := func(path string) any {
		argument, _ := json.Marshal(map[string]string{"id": "files", "path": path})
		got, err := l.phoneDo(t.Context(), "watch", argument)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := do(`C:\other.mkv`); got != (PhoneWatch{"denied"}) || l.layer() != stage.App {
		t.Errorf("refused: %+v, layer %q", got, l.layer())
	}
	if got := do(hiddenFile); got != (PhoneWatch{watchEngine}) || l.layer() != stage.Page {
		t.Errorf("without mpv: %+v, layer %q", got, l.layer())
	}
	if got := l.videos.engine.Status; got != engineAsk {
		t.Errorf("engine = %q", got)
	}
}
