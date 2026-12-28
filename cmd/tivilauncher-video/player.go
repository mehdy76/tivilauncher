package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"reflect"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/atomicfile"
	"tivilauncher/internal/mpv"
	"tivilauncher/internal/video"
)

const (
	// syncEvery is how often to look at where the video is: between two, it is computed.
	syncEvery = 5 * time.Second
	// keepEvery is how much is lost when the PC stops at once.
	keepEvery = 15 * time.Second
	// drift is what the computed position may be wrong by before the others are told.
	drift = 1.0
	// beforeEnd: skipping further would end the video by mistake.
	beforeEnd = 2.0
	// crashApart: an engine that crashes again sooner will not play this file.
	crashApart = time.Minute
	// lowestSubtitles is how high the menus may push them, in percent of the picture.
	lowestSubtitles = 30
	// receiverCodecs are the sounds that a receiver may decode itself.
	receiverCodecs = "ac3,eac3,dts,dts-hd,truehd"
)

// What went wrong. The page says what to do.
const (
	problemMissing    = "missing"
	problemUnreadable = "unreadable"
	problemEngine     = "engine"
)

// engine is mpv, or what stands for it in the tests.
type engine interface {
	Open(path string, start float64, subtitles bool) (entry int, err error)
	Command(words ...any) (json.RawMessage, error)
	Get(name string, value any) error
	Set(name string, value any) error
	Observe(names ...string) error
	Done() <-chan struct{}
	Close()
}

// observed are the properties that the view depends on.
var observed = []string{
	"pause", "paused-for-cache", "seeking", "eof-reached", "duration", "speed",
	"track-list", "chapter-list", "video-params", "hwdec-current",
}

// View is what the page shows. It is mirrored in frontend/src/video/types.ts.
type View struct {
	video.Playing
	Path     string    `json:"path,omitempty"` // never set: it hides that of Playing
	Serial   int       `json:"serial"`
	Video    int       `json:"video"` // another number for each one opened
	Error    string    `json:"error"`
	Ended    bool      `json:"ended"`
	Resumed  float64   `json:"resumed"` // where it started, when that was not the start
	Chapters []Chapter `json:"chapters"`
	Picture  Picture   `json:"picture"`
}

// Chapter is a part of a video.
type Chapter struct {
	Title string  `json:"title"`
	Time  float64 `json:"time"` // in seconds
}

// Picture says what is drawn, and how.
type Picture struct {
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	HDR      bool   `json:"hdr"`
	Codec    string `json:"codec"`
	Hardware bool   `json:"hardware"` // the graphics card decodes it
}

// player is what plays. All that it does is done by one goroutine, run, one thing at a
// time: the fields without a lock are its own.
type player struct {
	log   *slog.Logger
	start func(told func(mpv.Event)) (engine, error)
	tell  func() error // the launcher reads again what plays

	playingFile, settingsFile string
	places                    *video.Places

	work chan func()

	engine         engine
	view           View // being made, see publish
	previous, next string
	entry          int  // of what was opened last, in the events
	current        bool // the events are about it, and no more about the one before
	started        bool // something of it shows
	seeking, slow  bool // why it may have stopped
	kept           time.Time
	crashed        time.Time

	mu       sync.Mutex
	shown    View          // the last one told
	changed  chan struct{} // closed by the next one
	settings video.Settings
}

func newPlayer(log *slog.Logger, places *video.Places, playingFile, settingsFile string) *player {
	return &player{
		log: log, places: places, playingFile: playingFile, settingsFile: settingsFile,
		work: make(chan func(), 64), changed: make(chan struct{}),
		view:     View{Playing: video.Playing{Speed: 1, Loading: true, Audios: []video.Track{}, Subtitles: []video.Track{}}, Chapters: []Chapter{}},
		settings: video.ReadSettings(settingsFile),
	}
}

// post does something after what was asked before.
func (p *player) post(f func()) { p.work <- f }

// run works until ctx ends, then remembers where the video is.
func (p *player) run(ctx context.Context) {
	ticks := time.NewTicker(syncEvery)
	defer ticks.Stop()
	for {
		select {
		case f := <-p.work:
			f()
		case <-ticks.C:
			p.look()
		case <-ctx.Done():
			p.end()
			return
		}
	}
}

func (p *player) end() {
	p.sync()
	p.keep()
	if p.engine != nil {
		p.engine.Close()
	}
	_ = os.Remove(p.playingFile)
	_ = p.tell()
}

func (p *player) warn(what string, err error) {
	if err != nil {
		p.log.Warn("player", "doing", what, "error", err)
	}
}

// do gives an order that was validated.
func (p *player) do(o video.Order) {
	switch o.Do {
	case video.Open:
		start := 0.0
		if !o.Restart {
			start = p.places.Of(o.Path)
		}
		p.change(o.Path, start)
		return
	case video.Next, video.Previous:
		to := p.next
		if o.Do == video.Previous {
			to = p.previous
		}
		if to != "" {
			p.change(to, p.places.Of(to))
		}
		return
	}
	if p.view.Error != "" {
		if o.Do == video.Play || o.Do == video.Toggle { // try again
			p.crashed = time.Time{}
			p.open(p.view.Playing.Path, p.view.Position)
		}
		return
	}
	if p.engine != nil {
		p.warn(string(o.Do), p.obey(o))
	}
}

func (p *player) obey(o video.Order) error {
	switch o.Do {
	case video.Toggle:
		if p.view.Paused || p.view.Ended {
			return p.play()
		}
		return p.engine.Set("pause", true)
	case video.Play:
		return p.play()
	case video.Pause:
		return p.engine.Set("pause", true)
	case video.Seek:
		return p.seek(o.Value)
	case video.Skip:
		p.sync()
		to := p.view.Position + o.Value
		if d := p.view.Duration; d > 0 && o.Value > 0 {
			to = min(to, max(p.view.Position, d-beforeEnd))
		}
		return p.seek(max(0, to))
	case video.Audio:
		return p.choose("aid", int(o.Value), p.view.Audios)
	case video.Subtitle:
		return p.choose("sid", int(o.Value), p.view.Subtitles)
	case video.Speed:
		return p.engine.Set("speed", o.Value)
	}
	return nil
}

func (p *player) play() error {
	if p.view.Ended {
		if err := p.seek(0); err != nil {
			return err
		}
	}
	return p.engine.Set("pause", false)
}

// seek goes to a place exactly: by whole pictures, ten seconds forward could go back.
func (p *player) seek(to float64) error {
	_, err := p.engine.Command("seek", to, "absolute+exact")
	return err
}

// choose plays a track, 0 for none, and remembers its language for the next videos.
func (p *player) choose(property string, id int, tracks []video.Track) error {
	i := slices.IndexFunc(tracks, func(t video.Track) bool { return t.ID == id })
	if id != 0 && i < 0 {
		return errors.New("no such track")
	}
	var value any = "no"
	language := video.NoSubtitles
	if id != 0 {
		value, language = id, tracks[i].Language
	}
	if err := p.engine.Set(property, value); err != nil {
		return err
	}
	s := p.chosen()
	switch {
	case property == "sid" && language != "":
		s.SubtitleLanguage = language
	case property == "aid" && id != 0 && language != "":
		s.AudioLanguage = language
	default:
		return nil
	}
	if s.Validate() != nil {
		return nil // a language that is none
	}
	p.save(s)
	return p.languages(s)
}

// change plays another video, from a place in seconds.
func (p *player) change(path string, start float64) {
	p.sync()
	p.keep()
	p.crashed = time.Time{}
	s := p.chosen()
	s.AudioDelay, s.SubtitleDelay = 0, 0
	p.mu.Lock()
	p.settings = s
	p.mu.Unlock()
	p.view.Video++
	p.open(path, start)
	p.view.Resumed = start
	p.publish()
	// After the video, which need not wait for a slow folder.
	p.previous, p.next = video.Neighbours(path)
	p.view.Previous, p.view.Next, p.view.NextTitle = p.previous != "", p.next != "", ""
	if p.next != "" {
		p.view.NextTitle = video.Title(p.next)
	}
	p.publish()
}

func (p *player) open(path string, start float64) {
	before := p.view
	p.entry, p.current, p.started, p.seeking, p.slow = 0, false, false, false, false
	p.previous, p.next = "", ""
	p.view = View{
		Playing: video.Playing{
			Path: path, Title: video.Title(path), Position: start, At: time.Now(), Loading: true, Speed: before.Speed,
			Audios: []video.Track{}, Subtitles: []video.Track{},
		},
		Video: before.Video, Chapters: []Chapter{},
	}
	if before.Playing.Path == path { // again
		p.previous, p.next = video.Neighbours(path)
		p.view.Previous, p.view.Next, p.view.NextTitle = before.Previous, before.Next, before.NextTitle
	}
	p.publish()
	if _, err := os.Stat(path); err != nil {
		if p.engine != nil {
			_, err := p.engine.Command("stop")
			p.warn("stop", err)
		}
		p.fail(problemMissing)
		return
	}
	if err := p.launch(); err != nil {
		p.log.Error("mpv does not start", "error", err)
		p.fail(problemEngine)
		return
	}
	entry, err := p.engine.Open(path, start, p.chosen().SubtitleLanguage != video.NoSubtitles)
	if err != nil {
		p.warn("open", err)
		p.fail(problemEngine)
		return
	}
	p.entry = entry
}

func (p *player) fail(problem string) {
	p.view.Error, p.view.Loading = problem, false
	p.publish()
}

// launch starts the engine unless it runs.
func (p *player) launch() error {
	if p.engine != nil {
		return nil
	}
	var started engine
	started, err := p.start(func(e mpv.Event) {
		p.post(func() {
			if p.engine == started {
				p.event(e)
			}
		})
	})
	if err != nil {
		return err
	}
	p.engine = started
	go func() {
		<-started.Done()
		p.post(func() {
			if p.engine == started {
				p.died()
			}
		})
	}()
	s := p.chosen()
	return errors.Join(p.engine.Set("speed", p.view.Speed), p.languages(s), p.apply(s), p.engine.Observe(observed...))
}

// died starts the engine again where the video was, once.
func (p *player) died() {
	p.engine = nil
	if p.view.Error != "" {
		return
	}
	now := time.Now()
	again := now.Sub(p.crashed) > crashApart
	p.log.Error("mpv ended", "again", again)
	p.crashed = now
	if !again {
		p.view.Position, p.view.At = p.view.Now(now), now
		p.fail(problemEngine)
		return
	}
	paused := p.view.Paused
	p.open(p.view.Playing.Path, p.view.Now(now))
	if paused && p.engine != nil {
		p.warn("pause", p.engine.Set("pause", true))
	}
}

// event follows what the engine says.
func (p *player) event(e mpv.Event) {
	switch e.Event {
	case "start-file":
		p.current = e.Entry == p.entry
		return
	case "end-file":
		if e.Entry == p.entry && e.Reason == "error" && p.view.Error == "" {
			problem := problemUnreadable
			if _, err := os.Stat(p.view.Playing.Path); errors.Is(err, fs.ErrNotExist) {
				problem = problemMissing
			}
			p.fail(problem)
		}
		return
	}
	if !p.current || p.view.Error != "" {
		return
	}
	switch e.Event {
	case "file-loaded": // they may have changed just before
		p.warn("read the pause", p.engine.Get("pause", &p.view.Paused))
		p.warn("read the speed", p.engine.Get("speed", &p.view.Speed))
	case "playback-restart":
		p.started, p.seeking = true, false
		p.sync()
	case "property-change":
		if !p.property(e) {
			return
		}
	default:
		return
	}
	p.view.Loading = !p.started || p.seeking || p.slow
	p.publish()
}

// property reports whether it understood the change. Without a value, a property goes
// back to nothing.
func (p *player) property(e mpv.Event) bool {
	read := func(value any) bool { return len(e.Data) == 0 || json.Unmarshal(e.Data, value) == nil }
	switch e.Name {
	case "pause", "speed", "paused-for-cache", "seeking":
		defer p.sync() // what is computed starts again from there
	}
	switch e.Name {
	case "pause":
		return read(&p.view.Paused)
	case "speed":
		return read(&p.view.Speed)
	case "paused-for-cache":
		p.slow = false
		return read(&p.slow)
	case "seeking":
		p.seeking = false
		return read(&p.seeking)
	case "eof-reached":
		return p.reached(read)
	case "duration":
		p.view.Duration = 0
		return read(&p.view.Duration)
	case "track-list":
		var tracks []track
		ok := read(&tracks)
		p.tracks(tracks)
		return ok
	case "chapter-list":
		p.view.Chapters = []Chapter{}
		ok := read(&p.view.Chapters)
		if p.view.Chapters == nil {
			p.view.Chapters = []Chapter{}
		}
		return ok
	case "video-params":
		var params struct {
			W, H  int
			Gamma string
		}
		ok := read(&params)
		p.view.Picture.Width, p.view.Picture.Height = params.W, params.H
		p.view.Picture.HDR = params.Gamma == "pq" || params.Gamma == "hlg"
		return ok
	case "hwdec-current":
		used := ""
		ok := read(&used)
		p.view.Picture.Hardware = used != "" && used != "no"
		return ok
	}
	return false
}

func (p *player) reached(read func(any) bool) bool {
	ended := false
	if !read(&ended) {
		return false
	}
	p.view.Ended = ended
	if ended {
		p.view.Position, p.view.At = p.view.Duration, time.Now()
		p.keep()
	}
	return true
}

// track is one of mpv.
type track struct {
	ID       int    `json:"id"`
	Type     string `json:"type"`
	Selected bool   `json:"selected"`
	Lang     string `json:"lang"`
	Title    string `json:"title"`
	Codec    string `json:"codec"`
	Channels int    `json:"demux-channel-count"`
	Default  bool   `json:"default"`
	Forced   bool   `json:"forced"`
	External bool   `json:"external"`
	AlbumArt bool   `json:"albumart"`
}

func (p *player) tracks(all []track) {
	v := &p.view
	v.Audio, v.Subtitle, v.Audios, v.Subtitles, v.Picture.Codec = 0, 0, []video.Track{}, []video.Track{}, ""
	for _, t := range all {
		one := video.Track{
			ID: t.ID, Language: t.Lang, Title: t.Title, Codec: t.Codec, Channels: t.Channels,
			Default: t.Default, Forced: t.Forced, External: t.External,
		}
		switch t.Type {
		case "audio":
			v.Audios = append(v.Audios, one)
			if t.Selected {
				v.Audio = t.ID
			}
		case "sub":
			if t.External && t.Lang != "" {
				one.Title = "" // the name of its file
			}
			v.Subtitles = append(v.Subtitles, one)
			if t.Selected {
				v.Subtitle = t.ID
			}
		case "video":
			if t.Selected && !t.AlbumArt {
				v.Picture.Codec = t.Codec
			}
		}
	}
}

// sync reads where the video is. Without an answer, what is computed stands.
func (p *player) sync() {
	now := time.Now()
	position := p.view.Now(now)
	if p.engine != nil && p.started && p.view.Error == "" && !p.view.Ended {
		var at float64
		if p.engine.Get("time-pos", &at) == nil {
			position = max(0, at)
		}
	}
	p.view.Position, p.view.At = position, now
}

// look is done from time to time while something plays.
func (p *player) look() {
	if !p.started || p.view.Paused || p.view.Error != "" {
		return
	}
	p.sync()
	p.publish()
	if time.Since(p.kept) > keepEvery {
		p.keep()
	}
}

// keep remembers where the user is in the video.
func (p *player) keep() {
	if !p.started { // it would forget where the last time stopped
		return
	}
	p.kept = time.Now()
	p.warn("remember the place", p.places.Keep(p.view.Playing.Path, p.view.Position, p.view.Duration, p.kept))
}

// publish tells the page, and the launcher, when something changed other than the time
// that passes.
func (p *player) publish() {
	p.mu.Lock()
	if !news(p.shown, p.view) {
		p.mu.Unlock()
		return
	}
	p.view.Serial = p.shown.Serial + 1
	p.shown = p.view
	close(p.changed)
	p.changed = make(chan struct{})
	p.mu.Unlock()
	data, err := json.Marshal(p.view.Playing)
	if err == nil {
		err = atomicfile.Write(p.playingFile, data)
	}
	if err != nil {
		p.warn("tell the launcher", err)
		return
	}
	_ = p.tell() // without a launcher, nobody needs to know
}

func news(before, after View) bool {
	if math.Abs(before.Now(after.At)-after.Position) > drift {
		return true
	}
	before.Position, before.At, before.Serial = after.Position, after.At, after.Serial
	return !reflect.DeepEqual(before, after)
}

// state is what the page shows now.
func (p *player) state() (View, video.Settings) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shown.at(time.Now()), p.settings
}

func (v View) at(now time.Time) View {
	v.Position, v.At = v.Now(now), now
	return v
}

// after waits for a view newer than one, or returns false once ctx ends.
func (p *player) after(ctx context.Context, serial int) (View, bool) {
	for {
		p.mu.Lock()
		shown, changed := p.shown, p.changed
		p.mu.Unlock()
		if shown.Serial > serial {
			return shown.at(time.Now()), true
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return View{}, false
		}
	}
}

func (p *player) chosen() video.Settings {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.settings
}

func (p *player) save(s video.Settings) {
	p.mu.Lock()
	p.settings = s
	p.mu.Unlock()
	p.warn("save the settings", s.Save(p.settingsFile))
}

// choice is what the user changed in the options. The languages follow the tracks that
// are chosen: those of the page may be old.
func (p *player) choice(s video.Settings) {
	now := p.chosen()
	s.AudioLanguage, s.SubtitleLanguage = now.AudioLanguage, now.SubtitleLanguage
	p.save(s)
	if p.engine != nil {
		p.warn("apply the settings", p.apply(s))
	}
}

func (p *player) apply(s video.Settings) error {
	codecs, cut := "", 0.0
	if s.Passthrough {
		codecs = receiverCodecs
	}
	if s.Fit == video.FitFill {
		cut = 1
	}
	return errors.Join(
		p.engine.Set("audio-spdif", codecs), p.engine.Set("panscan", cut), p.engine.Set("sub-scale", float64(s.SubtitleSize)/100),
		p.engine.Set("audio-delay", s.AudioDelay), p.engine.Set("sub-delay", s.SubtitleDelay),
	)
}

// languages are for the next videos. Until subtitles were chosen once, only those that
// translate what is in a foreign language show over a sound that the user understands.
func (p *player) languages(s video.Settings) error {
	subtitles, matching := s.SubtitleLanguage, "yes"
	if subtitles == "" || subtitles == video.NoSubtitles {
		subtitles, matching = "", "forced"
	}
	const show = "subs-with-matching-audio"
	err := errors.Join(p.engine.Set("alang", s.AudioLanguage), p.engine.Set("slang", subtitles))
	shown := p.engine.Set(show, matching)
	if shown != nil && matching == "forced" {
		shown = p.engine.Set(show, "no") // mpv before 0.38, as in Ubuntu 24.04
	}
	return errors.Join(err, shown)
}

// cover moves the subtitles above the menus, which cover a part of the height. With
// left, a panel has the right of the screen: they must be seen while it changes them.
func (p *player) cover(bottom float64, left bool) {
	if p.engine != nil {
		side := "center"
		if left {
			side = "left"
		}
		p.warn("move the subtitles", errors.Join(
			p.engine.Set("sub-pos", max(lowestSubtitles, 100*(1-bottom))), p.engine.Set("sub-align-x", side),
		))
	}
}
