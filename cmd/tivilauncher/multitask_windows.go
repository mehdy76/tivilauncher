package main

import (
	"context"
	"errors"
	"slices"
	"time"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/config"
	"tivilauncher/internal/sound"
	"tivilauncher/internal/stage"
)

const (
	// announced is how long the user has to refuse what they, or the assistant, asked
	// for aloud.
	announced  = 3 * time.Second
	undoWindow = 6 * time.Second
	// paintWait is how long the page may take to draw a layer before it shows.
	paintWait = 200 * time.Millisecond
	// stagePoll catches what starts to play, or to make noise, behind.
	stagePoll = 2 * time.Second
	soundPoll = 400 * time.Millisecond // of the browser, while something plays behind it
)

// StageView tells the page which applications are open, and what it is over. It is
// mirrored in frontend/src/types.ts.
type StageView struct {
	Layer   stage.Layer  `json:"layer"`
	Open    []OpenApp    `json:"open"` // never null
	Place   apps.Place   `json:"place"`
	Pending *PendingView `json:"pending"`
	Undo    *UndoView    `json:"undo"`
}

// OpenApp is an application that runs.
type OpenApp struct {
	ID    string     `json:"id"`
	App   string     `json:"app"` // on the home screen
	Name  string     `json:"name"`
	Icon  string     `json:"icon"`
	Image string     `json:"image"`
	Hue   int        `json:"hue"`
	Mode  stage.Mode `json:"mode"`
	Heard bool       `json:"heard"`
	// Streams are the channels that the player of Twitch shows, the main one first.
	Streams []OpenStream `json:"streams,omitempty"`
	// Progress is the part of the video already seen, from 0 to 1.
	Progress float64 `json:"progress,omitempty"`
	// Music is for AirPlay without a picture: it has no window, but a screen of the page.
	Music *OpenMusic `json:"music,omitempty"`
}

// OpenMusic is what plays there.
type OpenMusic struct {
	Title string `json:"title"`
	Cover string `json:"cover"`
}

// PendingView is what will be done unless the user refuses.
type PendingView struct {
	Action string `json:"action"`
	Name   string `json:"name"`
	MS     int64  `json:"ms"`
	ID     uint64 `json:"id"`
}

// UndoView is what can be taken back.
type UndoView struct {
	Name string `json:"name"`
	ID   uint64 `json:"id"`
}

// Actions that are announced.
const (
	soonOpen  = "open"
	soonClose = "close"
	soonPlay  = "play"
)

// multitask is the part of the Launcher that shares the screen. Its fields change
// under Launcher.mu.
type multitask struct {
	stage   stage.Stage
	place   apps.Place // of the corner
	room    string     // side of the screen that the page needs
	quiet   bool       // listening to the user
	voices  int        // reading aloud
	pending *pending
	undo    *undo
	count   uint64 // of the pending and undo ones
	adding  *adding
	streams []string // that the player shows, the main one first
	// silenced was paused in the corner for the radio: it plays again once chosen.
	silenced string
	raise    bool // the page must come to the front, even if it should be there already

	painted stage.Layer
	paint   chan struct{} // painted changed
	wake    chan struct{} // for direct
	preview func([]PreviewArea)
}

type pending struct {
	PendingView
	timer *time.Timer
}

// adding is a channel being chosen to go next to those of the player, or instead.
type adding struct {
	corner    string // what was in the corner before the player
	replacing bool   // nothing can go next to what plays
	leaving   bool   // the user goes back to the list, and need not return
}

type undo struct {
	UndoView
	before stage.Stage
	place  apps.Place
}

func newMultitask() multitask {
	return multitask{
		stage: stage.Stage{Quiet: browserID},
		place: apps.BottomRight, paint: make(chan struct{}, 1), wake: make(chan struct{}, 1), preview: func([]PreviewArea) {},
	}
}

// poke wakes the reader of a channel of one element.
func poke(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// arrange changes the stage. What Windows shows follows, in direct.
func (l *Launcher) arrange(change func(s *stage.Stage)) {
	l.mu.Lock()
	corner, main, layer := l.multi.stage.Corner(), l.multi.stage.Main(), l.multi.stage.Layer()
	change(&l.multi.stage)
	l.multi.undo = nil
	// An application that takes the screen, or goes to the corner, is heard. The browser
	// may have nothing to say.
	heard := l.multi.stage.Layer() == stage.App && l.multi.stage.Main() != browserID || l.multi.stage.Corner() != "" && l.multi.stage.Corner() != corner
	// Music may have started over what shows already: both are then heard.
	shows := layer != stage.Page && l.multi.stage.Main() == main || l.multi.stage.Main() == "" && l.multi.stage.Corner() == main
	l.mu.Unlock()
	if heard {
		l.radio.Stop()
		if !shows {
			l.hushMusic()
		}
	}
	l.publish()
	poke(l.multi.wake)
}

func (l *Launcher) layer() stage.Layer {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.multi.stage.Layer()
}

func (l *Launcher) isOpen(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.multi.stage.Has(id)
}

// stageView needs l.mu.
func (l *Launcher) stageView() StageView {
	m := &l.multi
	view := StageView{Layer: m.stage.Layer(), Open: []OpenApp{}, Place: m.place}
	images := l.siteImages()
	for _, o := range m.stage.List() {
		app := l.tile(o.ID)
		open := OpenApp{ID: o.ID, App: app.ID, Name: app.Name, Icon: app.Icon, Image: images[app.ID], Hue: app.Hue, Mode: o.Mode, Heard: o.Heard}
		if o.ID == playerID {
			for _, login := range m.streams {
				open.Streams = append(open.Streams, OpenStream{Login: login, Name: login})
			}
		}
		if o.ID == videoID {
			open.Progress = l.videoProgress()
		}
		view.Open = append(view.Open, open)
	}
	if music := l.openMusic(); music != nil {
		at := 0 // after those that show
		for at < len(view.Open) && (view.Open[at].Mode == stage.Main || view.Open[at].Mode == stage.Corner) {
			at++
		}
		view.Open = slices.Insert(view.Open, at, *music)
	}
	if m.pending != nil {
		p := m.pending.PendingView
		view.Pending = &p
	}
	if m.undo != nil {
		u := m.undo.UndoView
		view.Undo = &u
	}
	return view
}

// tile returns the application of the home screen that stands for one that runs. It
// needs l.mu.
func (l *Launcher) tile(id string) config.App {
	if id == browserID {
		if i := l.siteTile(); i >= 0 {
			return l.cfg.Apps[i]
		}
		return config.App{ID: id, Name: "Internet", Icon: "browser"}
	}
	if id == videoID {
		return l.videoTile()
	}
	if isCast(id) {
		return castTile(id)
	}
	i := slices.IndexFunc(l.cfg.Apps, func(app config.App) bool {
		return app.ID == id || id == playerID && app.View == config.ViewTwitch
	})
	if i < 0 {
		return config.App{ID: id, Name: "Twitch"} // hidden from the settings by hand
	}
	return l.cfg.Apps[i]
}

// appsChanged follows the applications that open. Those that close come through
// appClosed.
func (l *Launcher) appsChanged() {
	var opened []string
	l.mu.Lock()
	for _, state := range l.apps.States() {
		if state.Status == apps.StatusRunning && !l.multi.stage.Has(state.ID) {
			opened = append(opened, state.ID)
		}
	}
	l.mu.Unlock()
	for _, id := range opened {
		if l.apps.Active() == id {
			l.arrange(func(s *stage.Stage) { s.Full(id) })
		} else {
			// Left while it was starting.
			l.arrange(func(s *stage.Stage) { s.Add(id) })
		}
	}
	if len(opened) == 0 {
		l.publish()
	}
}

func (l *Launcher) appClosed(id string, _ bool) {
	if slices.ContainsFunc(l.apps.States(), func(s apps.State) bool {
		return s.ID == id && (s.Status == apps.StatusStarting || s.Status == apps.StatusRunning)
	}) {
		return // told late, it is open again
	}
	l.mu.Lock()
	switch id {
	case playerID:
		l.multi.streams = nil
	case videoID:
		l.videos.playing = nil
	}
	l.mu.Unlock()
	l.castClosed(id)
	l.arrange(func(s *stage.Stage) {
		if l.tile(id).Steam() && s.Main() == id && s.Layer() == stage.App {
			s.Over(stage.Home) // rather than another application, left open before the game
		}
		s.Closed(id)
	})
	l.refreshItems()
}

// bring opens an application, or gives it the screen if it is open. args name
// something to show.
func (l *Launcher) bring(id string, args ...string) error {
	if id != browserID {
		l.StopRadio() // before it makes a sound
	}
	var err error
	if len(args) == 0 {
		err = l.apps.Open(id)
	} else {
		err = l.apps.OpenWith(id, args...)
	}
	if err == nil && l.isOpen(id) {
		l.arrange(func(s *stage.Stage) { s.Full(id) })
	}
	return err
}

// holdHome is the Home button held: the list of the open applications, from
// anywhere. Without a main one, it shows over the page, even empty.
func (l *Launcher) holdHome() {
	if l.updating() || l.layer() == stage.Switcher {
		return
	}
	l.mu.Lock()
	leaves := floats(l.screen) || l.multi.stage.Layer() == stage.Page
	l.mu.Unlock()
	l.hush()
	l.CancelVideoEngine()
	l.setMenu(Menu{})
	l.CloseVoice(false)
	l.CancelPending()
	l.Cancel()
	if leaves {
		l.setScreen(screenHome)
	}
	l.arrange(func(s *stage.Stage) {
		s.Return()
		s.Over(stage.Switcher)
	})
	l.showHome()
}

// listedOverPage reports whether the list of the applications shows over the page.
func listedOverPage(s *stage.Stage) bool { return s.Layer() == stage.Switcher && s.Main() == "" }

// closeList closes that list, for what only goes over an application to find the home
// screen.
func (l *Launcher) closeList() {
	l.mu.Lock()
	listed := listedOverPage(&l.multi.stage)
	l.mu.Unlock()
	if listed {
		l.arrange(func(s *stage.Stage) { s.Return() })
	}
}

// GoHome is the Home button, for the page.
func (l *Launcher) GoHome() { l.goHome() }

var (
	errNotOpen       = errors.New("this application is not open")
	errUnknownAction = errors.New("unknown action")
)

// SwitchTo gives the screen to an open application. The one in the corner changes
// places with the main one.
func (l *Launcher) SwitchTo(id string) error {
	if l.isMusic(id) {
		l.showMusic()
		return nil
	}
	if !l.isOpen(id) {
		return errNotOpen
	}
	l.arrange(func(s *stage.Stage) { s.Full(id) })
	return nil
}

// FillScreen gives the screen to the application in the corner, which ends up empty.
func (l *Launcher) FillScreen(id string) error {
	if l.isMusic(id) {
		l.showMusic()
		return nil
	}
	if !l.isOpen(id) {
		return errNotOpen
	}
	l.arrange(func(s *stage.Stage) { s.Fill(id) })
	return nil
}

// PutInCorner makes an open application a small picture, without sound if another
// one shows. The user can take it back.
func (l *Launcher) PutInCorner(id string) error {
	if !l.isOpen(id) {
		return errNotOpen
	}
	l.mu.Lock()
	before, place := l.multi.stage.Clone(), l.multi.place
	from := before.Layer()
	name := l.tile(id).Name
	l.mu.Unlock()
	l.arrange(func(s *stage.Stage) {
		s.ToCorner(id)
		if s.Layer() == stage.Switcher {
			s.Return()
		}
	})
	if from != stage.Page && l.layer() == stage.Page {
		l.setScreen(screenHome) // to open something else
	}
	l.mu.Lock()
	l.multi.count++
	number := l.multi.count
	l.multi.undo = &undo{UndoView{name, number}, before, place}
	l.mu.Unlock()
	l.publish()
	time.AfterFunc(undoWindow, func() {
		l.mu.Lock()
		over := l.multi.undo != nil && l.multi.undo.ID == number
		if over {
			l.multi.undo = nil
		}
		l.mu.Unlock()
		if over {
			l.publish()
		}
	})
	return nil
}

// Reduce puts an open application away: it waits behind, paused, until it is chosen in
// the list. The home screen takes the place of the main one.
func (l *Launcher) Reduce(id string) error {
	if l.isMusic(id) {
		l.hushMusic()
		l.leaveMusic()
		return nil
	}
	if !l.isOpen(id) {
		return errNotOpen
	}
	from := l.layer()
	l.arrange(func(s *stage.Stage) {
		s.PutAway(id)
		if s.Layer() == stage.Switcher {
			s.Return()
		}
		// Its window fills the screen again, behind: it would cover the page.
		l.multi.raise = l.multi.raise || s.Layer() != stage.App
	})
	if from != stage.Page && l.layer() == stage.Page {
		l.setScreen(screenHome)
	}
	return nil
}

// Undo takes back the last application put in the corner.
func (l *Launcher) Undo() {
	l.mu.Lock()
	last := l.multi.undo
	l.mu.Unlock()
	if last == nil {
		return
	}
	// Nothing changed since: any change forgets it.
	l.arrange(func(s *stage.Stage) {
		*s = last.before.Clone()
		l.multi.place = last.place
	})
}

// MoveCorner puts the small picture in another corner.
func (l *Launcher) MoveCorner(place apps.Place) error {
	if !slices.Contains([]apps.Place{apps.TopLeft, apps.TopRight, apps.BottomLeft, apps.BottomRight}, place) {
		return errors.New("unknown corner")
	}
	l.arrange(func(*stage.Stage) { l.multi.place = place })
	return nil
}

// MakeRoom moves the small picture away from a side that the page needs: "left",
// "right", "bottom", or "" for none. The picture is above the page.
func (l *Launcher) MakeRoom(side string) {
	l.mu.Lock()
	l.multi.room = side
	l.mu.Unlock()
	poke(l.multi.wake)
}

// freeCorner is where the small picture goes, given the side that the page needs.
func freeCorner(place apps.Place, room string) apps.Place {
	switch {
	case room == "left" && place == apps.TopLeft:
		return apps.TopRight
	case room == "left" && place == apps.BottomLeft:
		return apps.BottomRight
	case room == "right" && place == apps.TopRight:
		return apps.TopLeft
	case room == "right" && place == apps.BottomRight:
		return apps.BottomLeft
	case room == "bottom" && place == apps.BottomLeft:
		return apps.TopLeft
	case room == "bottom" && place == apps.BottomRight:
		return apps.TopRight
	}
	return place
}

// CloseApp ends an open application.
func (l *Launcher) CloseApp(id string) error {
	if l.isMusic(id) {
		l.endMusic()
		l.leaveMusic()
		return nil
	}
	if !l.isOpen(id) {
		return errNotOpen
	}
	go func() {
		l.finish(id)
		if id == playerID {
			l.left()
		}
	}()
	return nil
}

// finishApp pauses an application, then closes it and waits.
func (l *Launcher) finishApp(id string) {
	// Jellyfin tells its server how far the user got when it stops. Our player of
	// videos keeps it as it closes, and would get the order too late.
	if id != videoID {
		l.pauseApp(id)
	}
	l.end(id)
}

// closeApps leaves the home screen alone and silent, for the TV to be turned off while
// the PC goes on. Steam stays open, silent: a game or a download may run.
func (l *Launcher) closeApps() {
	l.hush()
	l.StopRadio()
	l.endMusic()
	l.CancelVideoEngine()
	l.CancelPending()
	l.Cancel()
	var closing []string
	add := func(id string) {
		if !l.tile(id).Steam() && !slices.Contains(closing, id) {
			closing = append(closing, id)
		}
	}
	states := l.apps.States()
	l.mu.Lock()
	for _, open := range l.multi.stage.List() {
		add(open.ID)
	}
	for _, state := range states {
		if state.Status == apps.StatusStarting || state.Status == apps.StatusRunning {
			add(state.ID)
		}
	}
	l.mu.Unlock()
	l.setMenu(Menu{})
	l.setScreen(screenHome)
	l.arrange(func(s *stage.Stage) {
		if corner := s.Corner(); corner != "" && l.tile(corner).Steam() {
			s.Full(corner) // it would go on showing, and be heard
		}
		s.Leave()
	})
	l.showHome()
	for _, id := range closing {
		go l.finish(id)
	}
}

// end closes an application and waits. Windows would remember that it was silent, for
// the next time and for any other program that shares its engine.
func (l *Launcher) end(id string) {
	if _, err := sound.Mute(l.apps.Exe(id), false); err != nil {
		l.log.Warn("cannot give its sound back", "app", id, "error", err)
	}
	l.apps.Close(id)
}

// ReturnToApp gives the remote back to the application under the page, or to the
// player when no channel is added to it after all.
func (l *Launcher) ReturnToApp() {
	l.mu.Lock()
	adding := l.isAdding()
	l.mu.Unlock()
	if adding {
		l.arrange(func(s *stage.Stage) { s.Full(playerID) })
		l.added()
	} else if l.layer() != stage.Page {
		l.closePanel()
		l.arrange(func(s *stage.Stage) { s.Return() })
	}
}

// Soon opens or closes an application in a moment, unless the user refuses: speech
// recognition makes mistakes, and may hear the film.
func (l *Launcher) Soon(action, id string) error {
	l.mu.Lock()
	name := l.tile(id).Name
	l.mu.Unlock()
	switch action {
	case soonOpen:
		if !slices.ContainsFunc(l.appList(), func(app config.App) bool { return app.ID == id }) {
			return apps.ErrUnknown
		}
		l.announce(action, name, func() error { return l.Open(id) })
	case soonClose:
		if !l.isOpen(id) && !l.isMusic(id) {
			return errNotOpen
		}
		l.announce(action, name, func() error { return l.CloseApp(id) })
	default:
		return errUnknownAction
	}
	return nil
}

func (l *Launcher) announce(action, name string, do func() error) {
	l.CancelPending()
	l.mu.Lock()
	l.multi.count++
	next := &pending{PendingView: PendingView{action, name, announced.Milliseconds(), l.multi.count}}
	l.multi.pending = next
	next.timer = time.AfterFunc(announced, func() {
		l.mu.Lock()
		due := l.multi.pending == next
		if due {
			l.multi.pending = nil
		}
		l.mu.Unlock()
		if !due {
			return
		}
		if err := do(); err != nil {
			l.log.Error("cannot do what was announced", "action", action, "error", err)
		}
		l.publish()
	})
	l.mu.Unlock()
	l.publish()
}

// CancelPending gives up on what was announced.
func (l *Launcher) CancelPending() {
	l.mu.Lock()
	was := l.multi.pending
	l.multi.pending = nil
	if was != nil {
		was.timer.Stop()
	}
	l.mu.Unlock()
	if was != nil {
		l.publish()
	}
}

// disturbs carries out what the assistant decided: at once on the page, after a
// notice over an application.
func (l *Launcher) disturbs(action, name string, do func() error) error {
	if l.layer() != stage.Card {
		return do()
	}
	l.announce(action, name, do)
	return nil
}

// LayerReady tells that the page has drawn a layer.
func (l *Launcher) LayerReady(layer stage.Layer) {
	l.mu.Lock()
	l.multi.painted = layer
	l.mu.Unlock()
	poke(l.multi.paint)
}

// PreviewArea is where the page wants the live picture of an application, as parts
// of the screen. For one stream of the player, its login follows the ID, after a colon.
type PreviewArea struct {
	ID     string  `json:"id"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Preview shows live pictures above the page, in the list of the applications.
func (l *Launcher) Preview(areas []PreviewArea) {
	if l.layer() != stage.Switcher {
		areas = nil
	}
	l.multi.preview(areas)
}

// listening silences every application while the user speaks.
func (l *Launcher) listening(yes bool) {
	l.mu.Lock()
	changed := l.multi.quiet != yes
	l.multi.quiet = yes
	l.mu.Unlock()
	if changed {
		poke(l.multi.wake)
	}
}

// speaking silences every application until the voice of the assistant ends.
func (l *Launcher) speaking(done <-chan struct{}) {
	count := func(n int) {
		l.mu.Lock()
		l.multi.voices += n
		l.mu.Unlock()
		poke(l.multi.wake)
		go l.publish() // the caller may hold the assistant, which a snapshot reads
	}
	count(1)
	go func() {
		<-done
		count(-1)
	}()
}

// comeForward puts the page in front, unless an application has the remote.
func (l *Launcher) comeForward() {
	l.mu.Lock()
	l.multi.raise = true
	l.mu.Unlock()
	poke(l.multi.wake)
}

// hands act on the windows. The tests replace them.
type hands interface {
	place(id string, place apps.Place)
	strays(id string, place apps.Place) bool // from its place
	// fade makes the small pictures of an application transparent: itself in the corner,
	// and those that the player of Twitch shows wherever it is.
	fade(id string, corner bool, transparency int)
	focus(id string)
	mute(id string, muted bool)
	sounds(id string) bool // right now
	pause(id string) int   // how many were playing
	resume(id string)
	raise() // the page
	lower()
	onTop(id string)
	keepOnTop(id string) // if another program went over it
	under(id string)     // right below the page
}

// shown is what direct last did for an application.
type shown struct {
	place   apps.Place
	muted   bool
	playing bool
	resume  bool // it was playing when it was paused
	tries   int  // to make it fill the screen again
	faded   faded
}

type faded struct {
	corner       bool
	transparency int
}

// mostTries is how many times in a row a window that does not fill the screen is put back.
const mostTries = 3

// fillsScreen is for our own programs, whose windows Wails may move once more after they
// show. Others know better: a game may choose its size.
func fillsScreen(id string) bool { return id == playerID || id == browserID || id == videoID }

// director makes Windows follow the stage. A single goroutine owns it.
type director struct {
	l     *Launcher
	hands hands
	apps  map[string]*shown
	layer stage.Layer
	main  string
	menu  bool
	sound int // for how many looks in a row the browser has been making one
}

// direct runs until ctx ends.
func (l *Launcher) direct(ctx context.Context, h hands) {
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	ticker := time.NewTicker(stagePoll)
	defer ticker.Stop()
	ear := time.NewTicker(soundPoll)
	defer ear.Stop()
	for {
		select {
		case <-ctx.Done():
			for id := range d.apps {
				h.mute(id, false)
				h.fade(id, false, 0)
			}
			return
		case <-l.multi.wake:
			d.follow(false)
		case <-ticker.C:
			d.follow(true)
		case <-ear.C:
			d.listen()
		}
	}
}

// listen pauses what goes on behind the browser, once a page makes a sound that lasts.
func (d *director) listen() {
	l := d.l
	l.mu.Lock()
	s := &l.multi.stage
	waiting := s.Shows(browserID) && !l.multi.quiet && l.multi.voices == 0 && (s.Kept() != "" || l.radio.Playing())
	l.mu.Unlock()
	if !waiting || !d.hands.sounds(browserID) {
		d.sound = 0
		return
	}
	if d.sound++; d.sound < 2 {
		return
	}
	d.sound = 0
	l.StopRadio()
	l.arrange((*stage.Stage).Alone)
}

// follow does what changed since the last time. With again, it also repeats what an
// application may have undone by itself.
func (d *director) follow(again bool) {
	l := d.l
	l.mu.Lock()
	m := &l.multi
	list, layer, main, quiet := m.stage.List(), m.stage.Layer(), m.stage.Main(), m.quiet || m.voices > 0
	corner, transparency := freeCorner(m.place, m.room), l.cfg.UI.Transparency
	raise, menu := m.raise, l.menu.Open || floats(l.screen)
	m.raise = false
	silenced := m.silenced
	if layer == stage.App && main == silenced {
		m.silenced = ""
	} else {
		silenced = ""
	}
	l.mu.Unlock()

	for id := range d.apps {
		if !slices.ContainsFunc(list, func(o stage.Open) bool { return o.ID == id }) {
			delete(d.apps, id)
		}
	}
	// The sound first: it must stop at once.
	for _, o := range list {
		s := d.apps[o.ID]
		if s == nil {
			// Windows remembers that an application was mute, even after a crash.
			s = &shown{place: apps.Full, muted: true, playing: true}
			d.apps[o.ID] = s
			if o.Plays && showsPages(o.ID) {
				d.hands.resume(o.ID) // a launcher that crashed may have left it at rest
			}
		}
		if muted := !o.Heard || quiet; muted != s.muted || again {
			s.muted = muted
			d.hands.mute(o.ID, muted)
		}
	}
	if again {
		// The small picture may have gone back to full screen by itself.
		for id, s := range d.apps {
			switch {
			case s.place == apps.Full:
				if layer != stage.App || id != main || !fillsScreen(id) {
					continue
				}
				if !d.hands.strays(id, apps.Full) {
					s.tries = 0
				} else if s.tries++; s.tries <= mostTries {
					s.place = ""
				}
			case d.hands.strays(id, s.place):
				s.place = ""
			case layer == stage.App:
				d.hands.keepOnTop(id) // over a game, which may have taken its height
			}
		}
	}
	d.fade(list, transparency, false, again) // before it fills the screen
	moved := d.arrange(list, main, corner)
	d.fade(list, transparency, true, again)
	d.change(layer, main, raise, menu)
	if moved && menu && layer != stage.App {
		d.stack(layer, menu)
	}
	for _, o := range list {
		s := d.apps[o.ID]
		switch {
		case o.ID == silenced:
			s.playing, s.resume = true, false
			d.hands.resume(o.ID)
		case o.Plays && !s.playing:
			s.playing = true
			if s.resume {
				d.hands.resume(o.ID)
			}
			s.resume = false
		case !o.Plays && s.playing:
			s.playing = false
			s.resume = d.hands.pause(o.ID) > 0
		case !o.Plays && again:
			// A video may start late, or follow another.
			if d.hands.pause(o.ID) > 0 {
				s.resume = true
			}
		}
	}
}

// fade follows the transparency chosen, for the applications in the corner or for the
// others. With again, it repeats it: some players make a new window in full screen.
func (d *director) fade(list []stage.Open, transparency int, corner, again bool) {
	for _, o := range list {
		if (o.Mode == stage.Corner) != corner {
			continue
		}
		s, wanted := d.apps[o.ID], faded{corner, transparency}
		if again || s.faded != wanted && (corner || s.faded.corner || o.ID == playerID || o.ID == videoID) {
			d.hands.fade(o.ID, corner, transparency)
		}
		s.faded = wanted
	}
}

// arrange moves the windows. One that moves comes above the others, so the main one
// goes last. It reports whether one moved.
func (d *director) arrange(list []stage.Open, main string, corner apps.Place) (moved bool) {
	for _, o := range list {
		s, place := d.apps[o.ID], apps.Full
		if o.Mode == stage.Corner {
			place = corner
		}
		if s.place != place {
			s.place = place
			if o.ID != main {
				d.hands.place(o.ID, place)
			}
			moved = true
		}
	}
	if main != "" && (moved || main != d.main) {
		d.hands.place(main, apps.Full)
	}
	return moved
}

// change gives the front to the page or to the main application. The Power menu and
// the panels, in the middle, go above the small picture as well.
func (d *director) change(layer stage.Layer, main string, raise, menu bool) {
	was, before, had := d.layer, d.main, d.menu
	d.layer, d.main, d.menu = layer, main, menu
	if was == stage.Switcher && layer != was {
		d.l.multi.preview(nil)
	}
	if layer == stage.App {
		if was != layer || before != main {
			d.hands.focus(main)
			d.hands.lower()
		}
		return
	}
	if was == layer && !raise && menu == had {
		return
	}
	d.waitPaint(layer)
	if was == stage.App || raise {
		d.hands.raise()
	}
	d.stack(layer, menu)
}

// stack puts the small picture above the page, or below what the page shows in the
// middle.
func (d *director) stack(layer stage.Layer, menu bool) {
	for id, s := range d.apps {
		switch {
		// The list over an application: the page, transparent, lies above the small
		// picture. Over the page, which is opaque, it stays above, away from the list
		// (see MakeRoom).
		case s.place == apps.Full || layer == stage.Switcher && d.main != "":
		case menu:
			d.hands.under(id)
		default:
			d.hands.onTop(id)
		}
	}
}

// waitPaint keeps what the page showed before from flashing.
func (d *director) waitPaint(layer stage.Layer) {
	deadline := time.After(paintWait)
	for {
		d.l.mu.Lock()
		done := d.l.multi.painted == layer
		d.l.mu.Unlock()
		if done {
			return
		}
		select {
		case <-d.l.multi.paint:
		case <-deadline:
			return
		}
	}
}
