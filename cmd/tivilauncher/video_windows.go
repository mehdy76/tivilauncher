package main

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/config"
	"tivilauncher/internal/extras"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/video"
)

// videoID is the player of the files of the PC, an application that the home screen
// does not list either.
const videoID = "video-player"

// videoHue is that of its card in the open applications.
const videoHue = 230

// What the page shows about the engine, mpv.
const (
	engineAsk         = "ask" // before the first download
	engineDownloading = "downloading"
	engineFailed      = "failed"
)

// Why the engine was not installed. The page says what to do.
const (
	problemOffline = "offline"
	problemDisk    = "disk"
	problemOther   = "failed"
)

// EngineState is mirrored in frontend/src/types.ts. It is empty when there is nothing
// to say.
type EngineState struct {
	Status  string `json:"status"`
	Percent int    `json:"percent"`
	Problem string `json:"problem,omitempty"`
}

// VideoView is what the page and the phones see of the video that plays. It is
// mirrored in frontend/src/types.ts.
type VideoView struct {
	video.Playing
	Path string `json:"path,omitempty"` // never set: it hides that of Playing
	App  string `json:"app"`            // to arrange it as an open application
}

// videos is the part of the Launcher that plays the files of the PC. Its fields change
// under Launcher.mu.
type videos struct {
	playing *video.Playing // nil while the player is closed
	from    string         // screen that the video was chosen from
	engine  EngineState
	wanted  video.Order // to open once the engine is there
	stop    context.CancelFunc
	attempt uint64 // of the download, to ignore one given up

	data string // folder where the player says what it plays
	// The tests replace these.
	installed func() bool
	install   func(ctx context.Context, progress func(done, total int64)) error
	tell      func(args ...string) error
}

func (l *Launcher) newVideos(data string) {
	dir := filepath.Join(data, "mpv")
	l.videos = videos{
		data: data, stop: func() {},
		installed: func() bool { return extras.EngineInstalled(dir) },
		install: func(ctx context.Context, progress func(done, total int64)) error {
			return extras.InstallEngine(ctx, dir, progress)
		},
		tell: func(args ...string) error { return l.apps.Tell(videoID, args...) },
	}
}

// PlayFile plays a file of the PC full screen, from where the user stopped unless
// restart. The first time, the page offers to download mpv, then the video starts.
// Its path is never logged.
func (l *Launcher) PlayFile(path string, restart bool) error {
	order := video.Order{Path: path, Restart: restart}
	if err := order.Validate(); err != nil {
		return err
	}
	if l.updating() {
		return errBusy
	}
	l.hush()
	ready := l.videos.installed()
	l.mu.Lock()
	l.videos.from, l.videos.wanted = l.screen, order
	switch {
	case ready:
		l.videos.engine = EngineState{}
	case l.videos.engine.Status != engineDownloading:
		l.videos.engine = EngineState{Status: engineAsk}
	}
	l.mu.Unlock()
	if !ready {
		if layer := l.layer(); layer != stage.Page && layer != stage.Home {
			l.arrange((*stage.Stage).Keep) // a phone asked: the panel is on the page
		}
		l.publish()
		return nil
	}
	return l.openVideo(order)
}

func (l *Launcher) openVideo(order video.Order) error {
	l.mu.Lock()
	ui := l.cfg.UI
	l.mu.Unlock()
	if l.isOpen(videoID) && l.apps.Window(videoID) != 0 {
		return l.bring(videoID, order.Args()...)
	}
	l.closed(videoID)
	return l.apps.Open(videoID, append(order.Args(), "--language="+ui.Language, "--theme="+ui.Theme, "--highlight="+ui.Highlight, "--scale="+strconv.Itoa(ui.Scale), "--device="+l.device())...)
}

// Video gives an order to the video that plays, without moving the focus.
func (l *Launcher) Video(do string, value float64) error {
	order := video.Order{Do: video.Do(do), Value: value}
	if order.Do == video.Open || order.Validate() != nil {
		return errUnknownAction
	}
	if !l.isOpen(videoID) {
		return errNotOpen
	}
	return l.videos.tell(order.Args()...)
}

// pauseVideo tells the player itself: Windows knows mpv by a name that an mpv of the
// user has too. It returns how many videos were playing.
func (l *Launcher) pauseVideo() int {
	l.mu.Lock()
	playing := l.videos.playing != nil && !l.videos.playing.Paused
	l.mu.Unlock()
	if !playing {
		return 0
	}
	if err := l.Video(string(video.Pause), 0); err != nil {
		l.log.Warn("cannot pause", "app", videoID, "error", err)
		return 0
	}
	return 1
}

// InstallVideoEngine downloads mpv, then opens the video that waits for it.
func (l *Launcher) InstallVideoEngine() {
	l.mu.Lock()
	v := &l.videos
	if v.engine.Status != engineAsk && v.engine.Status != engineFailed {
		l.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.attempt++
	attempt, install := v.attempt, v.install
	v.stop, v.engine = cancel, EngineState{Status: engineDownloading}
	l.mu.Unlock()
	l.publish()
	go func() {
		defer cancel()
		l.engineDone(attempt, install(ctx, func(done, total int64) {
			l.engineProgress(attempt, int(done*100/max(total, 1)))
		}))
	}()
}

// engineProgress tells the page each percent, not each piece received.
func (l *Launcher) engineProgress(attempt uint64, percent int) {
	l.mu.Lock()
	changed := l.videos.attempt == attempt && l.videos.engine.Percent != percent
	if changed {
		l.videos.engine.Percent = percent
	}
	l.mu.Unlock()
	if changed {
		l.publish()
	}
}

func (l *Launcher) engineDone(attempt uint64, err error) {
	l.mu.Lock()
	v := &l.videos
	if v.attempt != attempt {
		l.mu.Unlock()
		return
	}
	order := v.wanted
	v.engine = EngineState{}
	if err != nil {
		v.engine = EngineState{Status: engineFailed, Problem: problemOf(err)}
	}
	l.mu.Unlock()
	l.publish()
	if err != nil {
		l.log.Error("mpv was not installed", "error", err)
	} else if !l.updating() {
		if err := l.openVideo(order); err != nil {
			l.log.Error("cannot open the video", "error", err)
		}
	}
}

func problemOf(err error) string {
	var network net.Error
	switch {
	case errors.Is(err, windows.ERROR_DISK_FULL), errors.Is(err, windows.ERROR_HANDLE_DISK_FULL):
		return problemDisk
	case errors.As(err, &network):
		return problemOffline
	}
	return problemOther
}

// CancelVideoEngine closes the panel about mpv, and gives up on its download.
func (l *Launcher) CancelVideoEngine() {
	l.mu.Lock()
	v := &l.videos
	shown := v.engine.Status != ""
	if shown {
		v.attempt++
		v.stop()
		v.engine = EngineState{}
	}
	l.mu.Unlock()
	if shown {
		l.publish()
	}
}

// videoChanged follows what the player says that it plays.
func (l *Launcher) videoChanged() {
	playing, ok := video.ReadPlaying(l.videos.data)
	// What a player that ended has left is not what plays.
	l.keepVideo(playing, ok && l.apps.Window(videoID) != 0)
}

func (l *Launcher) keepVideo(playing video.Playing, open bool) {
	l.mu.Lock()
	l.videos.playing = nil
	if open {
		l.videos.playing = &playing
	}
	l.mu.Unlock()
	l.publish()
}

// leaveVideo is Back in the player: the screen that the video was chosen from shows,
// while it goes on in the corner.
func (l *Launcher) leaveVideo() {
	l.mu.Lock()
	ready := l.multi.stage.Main() == videoID && l.multi.stage.Layer() != stage.Page
	from := l.videos.from
	l.mu.Unlock()
	if ready && !l.updating() {
		l.cornerUnder(videoID, from, func() {})
	}
}

// videoView needs l.mu. Its position is that of now.
func (l *Launcher) videoView() *VideoView {
	if l.videos.playing == nil {
		return nil
	}
	playing, now := *l.videos.playing, time.Now()
	playing.Path, playing.Position, playing.At = "", playing.Now(now), now
	return &VideoView{Playing: playing, App: videoID}
}

// videoTile needs l.mu. The video is named by its title.
func (l *Launcher) videoTile() config.App {
	name := "Vidéo"
	if l.cfg.UI.Language == "en" {
		name = "Video"
	}
	if l.videos.playing != nil && l.videos.playing.Title != "" {
		name = l.videos.playing.Title
	}
	return config.App{ID: videoID, Name: name, Icon: "video", Hue: videoHue}
}

// videoProgress needs l.mu. It is the part of the video already seen, 0 while unknown.
func (l *Launcher) videoProgress() float64 {
	p := l.videos.playing
	if p == nil || p.Duration <= 0 {
		return 0
	}
	return p.Now(time.Now()) / p.Duration
}
