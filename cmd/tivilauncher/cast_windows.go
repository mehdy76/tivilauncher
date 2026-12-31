package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/cast"
	"tivilauncher/internal/config"
	"tivilauncher/internal/extras"
	"tivilauncher/internal/firewall"
	"tivilauncher/internal/phone"
	"tivilauncher/internal/power"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/stage"
)

// The receivers are applications whose tiles tell how to use them. Each opens its window
// by itself, while a device shows its screen.
const (
	airplayID  = config.ViewAirPlay
	miracastID = config.ViewMiracast
)

func isCast(id string) bool { return id == airplayID || id == miracastID }

const airplayProgram = "uxplay.exe"

// More states of AirPlay, before it can start. The problems are those of the videos.
const (
	castDownloading cast.Status = "downloading"
	castMissing     cast.Status = "missing" // the download failed
)

const (
	// castWindowTime is how long the window may take once the picture comes.
	castWindowTime = 10 * time.Second
	castPoll       = 50 * time.Millisecond
	castWatch      = time.Second
	// musicTime is how long a device may take to be found, and to obey.
	musicTime = 6 * time.Second

	networkPoll = 3 * time.Second
	// wakeTime is how long the network may take to be there again once the PC wakes up.
	wakeTime = 10 * time.Second
	// asleep is how long without a look means that the PC slept.
	asleep = 30 * time.Second
)

// CastView is mirrored in frontend/src/types.ts.
type CastView struct {
	Name     string       `json:"name"` // of this TV, on the devices
	AirPlay  CastReceiver `json:"airplay"`
	Miracast CastReceiver `json:"miracast"`
	// Networks are where AirPlay can show, and Card the only one where it does, if any.
	Networks []phone.Address `json:"networks"`
	Card     string          `json:"card"`
	// Music is what a device plays with AirPlay without a picture, if any.
	Music *cast.Music `json:"music"`
}

// CastReceiver is one way to show a screen on the TV.
type CastReceiver struct {
	On   bool `json:"on"`
	Asks bool `json:"asks"` // each new device for a code
	cast.State
	Percent int `json:"percent,omitempty"` // of the download
}

// casting is the part of the Launcher that receives screens. Its fields change under
// Launcher.mu.
type casting struct {
	name              string
	airplay, miracast *cast.Receiver
	exe, own          string // the programs of AirPlay and of Miracast
	register, cache   string
	music             *cast.Player
	heard             bool // the music plays
	opened            bool // its screen, by itself
	silenced          bool // the music, for something else: it goes on once chosen

	getting cast.State // the download of AirPlay, empty without one
	percent int
	stop    context.CancelFunc
	attempt uint64 // of the download, to ignore one given up
	hidden  string // the code that the user has closed
	raised  bool   // the page is over an application, for the code
	// obstacle is why no device can see AirPlay, though it runs.
	obstacle firewall.Obstacle
	networks []phone.Address // of this PC, the usual one first
	started  []string        // the addresses where AirPlay shows since it started

	// The tests replace these. main gives the one that lets phones in.
	installed func() bool
	install   func(ctx context.Context, progress func(done, total int64)) error
	allow     func(receiver string) error
	reach     func(receiver string) (firewall.Obstacle, error)
	press     func(ctx context.Context, button string) error // of the device that plays
}

func airplayDir(data string) string { return filepath.Join(data, "uxplay") }
func airplayExe(data string) string { return filepath.Join(airplayDir(data), extras.CastProgram) }

func (l *Launcher) newCast(at paths) {
	name := "TiviLauncher"
	if host, err := os.Hostname(); err == nil && len(host) <= 15 { // Miracast takes 32 letters
		name += " (" + host + ")"
	}
	dir, exe := airplayDir(at.data), airplayExe(at.data)
	l.cast = casting{
		name: name, stop: func() {},
		exe: exe, own: filepath.Join(at.programs, programs.Miracast),
		register: filepath.Join(at.data, "airplay-devices.txt"), cache: filepath.Join(at.data, "airplay-plugins.bin"),
		music:     cast.NewPlayer(exe, l.musicChanged),
		airplay:   cast.New(l.log.With("source", airplayID), func(s cast.State) { l.castChanged(airplayID, s) }),
		miracast:  cast.New(l.log.With("source", miracastID), func(s cast.State) { l.castChanged(miracastID, s) }),
		installed: func() bool { return extras.CastInstalled(dir) },
		install: func(ctx context.Context, progress func(done, total int64)) error {
			return extras.InstallCast(ctx, dir, progress)
		},
		allow: func(string) error { return nil },
		reach: firewall.ObstacleTo,
	}
	l.cast.press = l.cast.music.Press
}

// runCast keeps the receivers that are on running.
func (l *Launcher) runCast(ctx context.Context) {
	l.followAirPlay(false)
	l.followMiracast(false)
	go l.cast.miracast.Run(ctx)
	go l.followNetwork(ctx)
	go l.cast.music.Run(ctx)
	l.cast.airplay.Run(ctx)
}

// network tells when AirPlay must start again: UxPlay only looks for the network when it
// starts, and stays out of sight when that comes later, changes, or was lost by a sleep.
type network struct {
	address string
	seen    time.Time
	due     time.Time // zero when nothing changed
}

func (n *network) changed(address string, now time.Time) bool {
	now = now.Round(0) // the other clock may stop while the PC sleeps
	if !n.seen.IsZero() && now.Sub(n.seen) > asleep {
		n.due = now.Add(wakeTime)
	}
	if address != n.address && !n.seen.IsZero() && n.due.IsZero() {
		n.due = now.Add(networkPoll) // it may still be changing
	}
	n.address, n.seen = address, now
	return !n.due.IsZero() && !now.Before(n.due) && address != ""
}

func (l *Launcher) followNetwork(ctx context.Context) {
	var n network
	ticker := time.NewTicker(networkPoll)
	defer ticker.Stop()
	for ; ctx.Err() == nil; waitTick(ctx, ticker) {
		now := phone.Addresses()
		l.mu.Lock()
		fresh := !slices.Equal(now, l.cast.networks)
		l.cast.networks = now
		ips := airplayAddresses(now, l.cfg.Cast.AirPlayCard)
		started := l.cast.started
		l.mu.Unlock()
		if fresh {
			l.publish() // they are in the settings
		}
		if !n.changed(strings.Join(ips, ","), time.Now()) {
			continue
		}
		// A network that comes and goes, of a VPN for one, does not stop what shows.
		busy := l.cast.airplay.State().Status == cast.Showing || l.cast.music.Music() != nil
		if busy && len(started) > 0 && slices.Contains(ips, started[0]) {
			continue
		}
		n.due = time.Time{}
		if l.castWanted().AirPlay && l.cast.installed() {
			l.log.Info("the network changed: AirPlay starts again")
			l.followAirPlay(false)
		}
	}
}

func waitTick(ctx context.Context, ticker *time.Ticker) {
	select {
	case <-ticker.C:
	case <-ctx.Done():
	}
}

// airplayAddresses are those where AirPlay shows: on the card that the user chose, or on
// all of them when there is none, or when it is gone.
func airplayAddresses(networks []phone.Address, card string) (ips []string) {
	for _, network := range networks {
		if network.Card == card {
			return []string{network.IP}
		}
		ips = append(ips, network.IP)
	}
	return ips
}

func (l *Launcher) receiver(id string) *cast.Receiver {
	if id == airplayID {
		return l.cast.airplay
	}
	return l.cast.miracast
}

func (l *Launcher) castWanted() config.Cast {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cfg.Cast
}

// followAirPlay starts or stops AirPlay after the option, and downloads it the first
// time. chosen is when the user has just turned it on: Windows may then ask for an
// administrator, to let phones in.
func (l *Launcher) followAirPlay(chosen bool) {
	if !l.castWanted().AirPlay {
		l.mu.Lock()
		l.cast.attempt++
		l.cast.stop()
		l.cast.getting = cast.State{}
		l.mu.Unlock()
		l.cast.airplay.Set(nil)
		return
	}
	if !l.cast.installed() {
		l.getAirPlay(chosen)
		return
	}
	start := func() {
		if l.castWanted().AirPlay { // the user may have changed their mind
			register := l.cast.register
			if l.castWanted().AirPlayOpen {
				register = ""
			}
			l.mu.Lock()
			l.cast.networks = phone.Addresses()
			ips := airplayAddresses(l.cast.networks, l.cfg.Cast.AirPlayCard)
			l.cast.started = ips
			l.mu.Unlock()
			p := cast.AirPlay(l.cast.exe, l.cast.name, register, l.cast.cache, ips, os.Environ())
			parse := p.Parse
			p.Parse = func(line string) (cast.State, bool) {
				l.cast.music.Line(line)
				return parse(line)
			}
			l.cast.airplay.Set(&p)
			go l.lookForObstacle()
		}
	}
	if !chosen {
		start()
		return
	}
	go func() {
		// First: the other way round, Windows would ask too.
		if err := l.cast.allow(l.cast.exe); err != nil {
			l.log.Warn("the firewall may stop AirPlay", "error", err)
		}
		start()
	}()
}

func (l *Launcher) lookForObstacle() {
	obstacle, err := l.cast.reach(l.cast.exe)
	if err != nil {
		l.log.Warn("the firewall did not answer", "error", err)
	}
	if obstacle != firewall.Clear {
		l.log.Warn("no device can see AirPlay", "reason", obstacle)
	}
	l.mu.Lock()
	changed := l.cast.obstacle != obstacle
	l.cast.obstacle = obstacle
	l.mu.Unlock()
	if changed {
		l.publish()
	}
}

func (l *Launcher) followMiracast(forget bool) {
	if !l.castWanted().Miracast {
		l.cast.miracast.Set(nil)
		return
	}
	p := cast.Miracast(l.cast.own, l.cast.name, forget, l.castWanted().MiracastOpen)
	l.cast.miracast.Set(&p)
}

// getAirPlay downloads UxPlay, then starts it.
func (l *Launcher) getAirPlay(chosen bool) {
	ctx, cancel := context.WithCancel(context.Background())
	l.mu.Lock()
	c := &l.cast
	c.stop()
	c.attempt++
	attempt := c.attempt
	c.stop, c.getting, c.percent = cancel, cast.State{Status: castDownloading}, 0
	l.mu.Unlock()
	l.publish()
	// change does nothing once the download is given up.
	change := func(f func() bool) (current bool) {
		l.mu.Lock()
		current = c.attempt == attempt
		changed := current && f()
		l.mu.Unlock()
		if changed {
			l.publish()
		}
		return current
	}
	go func() {
		defer cancel()
		err := c.install(ctx, func(done, total int64) {
			percent := int(done * 100 / max(total, 1))
			change(func() bool {
				was := c.percent
				c.percent = percent
				return was != percent
			})
		})
		current := change(func() bool {
			if c.getting = (cast.State{}); err != nil {
				c.getting = cast.State{Status: castMissing, Reason: problemOf(err)}
			}
			return true
		})
		switch {
		case !current:
		case err != nil:
			l.log.Error("UxPlay was not installed", "error", err)
		default:
			l.followAirPlay(chosen)
		}
	}()
}

// ForgetCast makes every device ask for a code again.
func (l *Launcher) ForgetCast() error {
	if err := os.Remove(l.cast.register); err != nil && !os.IsNotExist(err) {
		return err
	}
	if l.castWanted().AirPlay && l.cast.installed() {
		l.followAirPlay(false)
	}
	l.followMiracast(true)
	return nil
}

// castChanged follows what a receiver says.
func (l *Launcher) castChanged(id string, s cast.State) {
	if id == airplayID && s.Status != cast.Waiting && s.Status != cast.Asking {
		l.cast.music.Stop() // UxPlay has ended, or shows a picture
	}
	l.mu.Lock()
	l.cast.hidden = ""
	raised := l.cast.raised && s.Status != cast.Asking
	if raised {
		l.cast.raised = false
	}
	l.mu.Unlock()
	if raised && l.layer() == stage.Card {
		l.ReturnToApp()
	}
	switch s.Status {
	case cast.Asking:
		switch l.layer() {
		case stage.App:
			l.mu.Lock()
			l.cast.raised = true
			l.mu.Unlock()
			l.arrange(func(s *stage.Stage) { s.Over(stage.Card) })
		case stage.Page:
			l.showHome() // the screen may be dimmed
		}
	case cast.Showing:
		go l.castShows(id)
	}
	l.publish()
}

// musicChanged shows the music on the home screen when it starts. Over an application, or
// in another screen, it is only heard: nobody at the TV may have asked for it.
func (l *Launcher) musicChanged() {
	music := l.cast.music.Music()
	heard := music != nil
	l.mu.Lock()
	if !heard || music.Playing {
		l.cast.silenced = false
	}
	starts, ends := heard && !l.cast.heard, !heard && l.cast.heard
	l.cast.heard = heard
	screen := l.screen
	leaves := ends && l.cast.opened && screen == screenAirPlay
	if starts || ends {
		l.cast.opened = false
	}
	l.mu.Unlock()
	switch {
	case starts && l.layer() == stage.Page && !l.updating():
		l.hush()
		l.StopRadio()
		if screen == screenHome {
			l.mu.Lock()
			l.cast.opened = true
			l.mu.Unlock()
			l.setScreen(screenAirPlay)
			l.showHome() // the screen may be dimmed
		}
	case leaves:
		l.setScreen(screenHome)
	}
	l.publish()
}

// ControlMusic asks the device that plays music for "play", which also pauses, "next" or
// "previous". It gives false when the device did not obey.
func (l *Launcher) ControlMusic(button string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), musicTime)
	defer cancel()
	if err := l.cast.press(ctx, button); err != nil {
		l.log.Warn("the music cannot be controlled", "button", button, "error", err)
		return false
	}
	return true
}

// isMusic reports whether id is AirPlay with music: an open application, without a window.
func (l *Launcher) isMusic(id string) bool {
	return id == airplayID && l.cast.music.Music() != nil
}

// openMusic is its place among the open applications, nil without music. It needs l.mu.
func (l *Launcher) openMusic() *OpenApp {
	music := l.cast.music.Music()
	if music == nil || l.multi.stage.Has(airplayID) { // its picture is about to go
		return nil
	}
	app := l.tile(airplayID)
	open := &OpenApp{ID: airplayID, App: app.ID, Name: app.Name, Icon: app.Icon, Hue: app.Hue, Mode: stage.Paused, Heard: music.Playing, Music: &OpenMusic{music.Title, music.Cover}}
	switch {
	case l.screen == screenAirPlay && l.multi.stage.Layer() == stage.Page:
		open.Mode = stage.Main
	case music.Playing:
		open.Mode = stage.Behind
	}
	return open
}

// showMusic gives the screen to the music, which goes on if something else had paused it.
func (l *Launcher) showMusic() {
	l.hush()
	l.StopRadio()
	l.mu.Lock()
	resumes := l.cast.silenced
	l.cast.silenced = false
	l.mu.Unlock()
	l.setScreen(screenAirPlay)
	l.setMenu(Menu{})
	l.arrange((*stage.Stage).Leave)
	l.showHome()
	if resumes {
		go l.ControlMusic(cast.PressPlay)
	}
}

// leaveMusic goes back to the home screen from that of the music.
func (l *Launcher) leaveMusic() {
	l.mu.Lock()
	shows := l.screen == screenAirPlay
	l.mu.Unlock()
	if shows {
		l.setScreen(screenHome)
	}
	if l.layer() == stage.Switcher {
		l.publish() // the list stays
	}
}

// hushMusic pauses the music, for something else to be heard.
func (l *Launcher) hushMusic() {
	music := l.cast.music.Music()
	if music == nil || !music.Playing {
		return
	}
	go func() {
		if l.controlHeard(*music, "pause") {
			l.mu.Lock()
			l.cast.silenced = true
			l.mu.Unlock()
		}
	}()
}

// endMusic sends the device away. UxPlay cannot do that: it starts again.
func (l *Launcher) endMusic() {
	if l.cast.music.Music() == nil {
		return
	}
	l.cast.music.Stop()
	if l.castWanted().AirPlay && l.cast.installed() {
		l.followAirPlay(false)
	}
}

// controlHeard does what Control says to the music.
func (l *Launcher) controlHeard(music cast.Music, action string) bool {
	switch action {
	case "pause", "play":
		return music.Playing == (action == "pause") && l.ControlMusic(cast.PressPlay)
	case "next", "previous":
		return l.ControlMusic(action)
	}
	return false
}

// HideCastCode closes the notice with the code. The device can still use it.
func (l *Launcher) HideCastCode() {
	l.mu.Lock()
	l.cast.hidden = l.castCode()
	l.cast.raised = false
	l.mu.Unlock()
	if l.layer() == stage.Card {
		l.ReturnToApp()
	}
	l.publish()
}

func (l *Launcher) castCode() string {
	return l.cast.airplay.State().Code + l.cast.miracast.State().Code
}

// castShows gives the screen to a device that starts to show something. Over an
// application, it goes to the corner instead: nobody at the TV may have asked for it.
func (l *Launcher) castShows(id string) {
	receiver := l.receiver(id)
	shows := func() bool { return receiver.State().Status == cast.Showing }
	for deadline := time.Now().Add(castWindowTime); l.apps.Window(id) == 0; time.Sleep(castPoll) {
		if !shows() {
			return
		}
		if time.Now().After(deadline) {
			l.log.Warn("the picture has no window", "app", id)
			receiver.Closed()
			return
		}
	}
	window := l.apps.Window(id)
	l.bareCast(id, window)
	if err := l.apps.Adopt(id); err != nil {
		l.log.Warn("the picture has gone", "app", id, "error", err)
		receiver.Closed()
		return
	}
	for deadline := time.Now().Add(castWindowTime); !l.isOpen(id); time.Sleep(castPoll) {
		if !shows() || time.Now().After(deadline) {
			return
		}
	}
	l.placeCast(id)
	for ; shows(); time.Sleep(castWatch) {
		// The device may turn, for which UxPlay may open another window.
		if now := l.apps.Window(id); now != 0 && now != window {
			window = now
			l.bareCast(id, window)
		}
		l.mu.Lock()
		seen := l.multi.stage.Shows(id) || l.multi.stage.Corner() == id
		l.mu.Unlock()
		if seen {
			power.StayOn()
		}
	}
}

func (l *Launcher) placeCast(id string) {
	if l.updating() {
		return
	}
	if l.layer() != stage.Page {
		if err := l.PutInCorner(id); err != nil {
			l.log.Warn("the picture cannot go to the corner", "app", id, "error", err)
		}
		return
	}
	l.hush()
	l.StopRadio()
	l.arrange(func(s *stage.Stage) { s.Full(id) })
}

// bareCast takes the title bar away from the window of UxPlay. Ours has none.
func (l *Launcher) bareCast(id string, window uintptr) {
	if id != airplayID || window == 0 {
		return
	}
	if err := apps.Bare(window); err != nil {
		l.log.Warn("the picture keeps its borders", "app", id, "error", err)
	}
}

// castClosed tells a receiver that its window has gone.
func (l *Launcher) castClosed(id string) {
	if isCast(id) {
		l.receiver(id).Closed()
	}
}

// castTile is for a receiver whose tile was removed from the settings by hand.
func castTile(id string) config.App {
	list := config.DefaultLauncher().Apps
	return list[slices.IndexFunc(list, func(app config.App) bool { return app.ID == id })]
}

// castView needs l.mu.
func (l *Launcher) castView() CastView {
	view := CastView{
		Name: l.cast.name, Networks: l.cast.networks, Card: l.cfg.Cast.AirPlayCard, Music: l.cast.music.Music(),
		AirPlay:  CastReceiver{On: l.cfg.Cast.AirPlay, Asks: !l.cfg.Cast.AirPlayOpen, State: l.cast.airplay.State()},
		Miracast: CastReceiver{On: l.cfg.Cast.Miracast, Asks: !l.cfg.Cast.MiracastOpen, State: l.cast.miracast.State()},
	}
	if l.cast.getting.Status != "" {
		view.AirPlay.State, view.AirPlay.Percent = l.cast.getting, l.cast.percent
	}
	if view.AirPlay.Status == cast.Waiting {
		view.AirPlay.Reason = string(l.cast.obstacle)
	}
	if l.cast.hidden != "" && l.cast.hidden == l.castCode() {
		view.AirPlay.Code, view.Miracast.Code = "", ""
	}
	return view
}
