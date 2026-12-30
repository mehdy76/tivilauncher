package main

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/config"
	"tivilauncher/internal/stage"
)

// fakeHands write down what they are asked for.
type fakeHands struct {
	done    []string
	playing map[string]bool
	strayed string // the one that left its place
	sound   bool   // the browser makes one
}

func (h *fakeHands) note(format string, args ...any) {
	h.done = append(h.done, fmt.Sprintf(format, args...))
}
func (h *fakeHands) place(id string, p apps.Place) { h.note("%s %s", id, p) }
func (h *fakeHands) strays(id string, _ apps.Place) bool {
	is := h.strayed == id
	h.strayed = ""
	return is
}
func (h *fakeHands) fade(id string, corner bool, transparency int) {
	if transparency > 0 {
		h.note("%s corner=%v through=%d", id, corner, transparency)
	}
}
func (h *fakeHands) focus(id string)            { h.note("focus %s", id) }
func (h *fakeHands) mute(id string, muted bool) { h.note("%s muted=%v", id, muted) }
func (h *fakeHands) sounds(string) bool         { return h.sound }
func (h *fakeHands) resume(id string)           { h.note("resume %s", id); h.playing[id] = true }
func (h *fakeHands) raise()                     { h.note("raise") }
func (h *fakeHands) lower()                     { h.note("lower") }
func (h *fakeHands) onTop(id string)            { h.note("top %s", id) }
func (h *fakeHands) keepOnTop(id string)        { h.note("keep %s", id) }
func (h *fakeHands) under(id string)            { h.note("under %s", id) }
func (h *fakeHands) pause(id string) int {
	h.note("pause %s", id)
	if !h.playing[id] {
		return 0
	}
	h.playing[id] = false
	return 1
}

func (h *fakeHands) take() string {
	done := strings.Join(h.done, ", ")
	h.done = nil
	return done
}

func testLauncher(t *testing.T) *Launcher {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	return l
}

func TestDirector(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{"a": true, "b": true}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	full := func(id string) func() { return func() { l.arrange(func(s *stage.Stage) { s.Full(id) }) } }
	for i, step := range []struct {
		do   func()
		want string
	}{
		{full("a"), "a muted=false, a full, focus a, lower"},
		{full("b"), "b muted=false, a muted=true, b full, focus b, lower, pause a"},
		{func() { _ = l.PutInCorner("b") }, "a muted=false, b muted=true, b bottom-right, a full, focus a, lower, resume a"},
		{func() { l.MakeRoom("bottom") }, "b top-right, a full"},
		{func() { l.MakeRoom("") }, "b bottom-right, a full"},
		{func() { l.LayerReady(stage.Home); l.goHome(); l.comeForward() }, "raise, top b"},
		{func() { l.LayerReady(stage.Page); l.goHome(); l.comeForward() }, "a muted=true, b muted=false, raise, top b, pause a"},
		{func() { l.togglePower() }, "under b"},
		{func() { l.MakeRoom("bottom") }, "b top-right, a full, under b"},
		{func() { l.MakeRoom("") }, "b bottom-right, a full, under b"},
		{func() { l.togglePower() }, "top b"},
		{func() { _ = l.SwitchTo("b") }, "b full, focus b, lower"},
		{func() { l.LayerReady(stage.Menu); l.togglePower() }, "raise"},
		{func() { l.togglePower() }, "focus b, lower"},
		{func() { l.LayerReady(stage.Switcher); l.holdHome() }, "raise"},
		{l.ReturnToApp, "focus b, lower"},
		{func() { l.listening(true) }, "b muted=true"},
		{func() { l.listening(false) }, "b muted=false"},
		{func() { l.appClosed("b", true) }, "a muted=false, a full, focus a, lower, resume a"},
	} {
		step.do()
		d.follow(false)
		if got := h.take(); got != step.want {
			t.Errorf("step %d:\n got %s\nwant %s", i, got, step.want)
		}
	}
}

// What is put away waits behind, and never covers the page.
func TestReduce(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{"a": true, "b": true}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	l.arrange(func(s *stage.Stage) { s.Full("a"); s.Full("b"); s.ToCorner("a") })
	d.follow(false)
	h.take()
	l.LayerReady(stage.Page)
	for i, step := range []struct {
		id, want string
	}{
		{"b", "a muted=false, b muted=true, raise, top a, pause b"},
		{"a", "a muted=true, a full, raise, pause a"},
	} {
		if err := l.Reduce(step.id); err != nil {
			t.Fatal(err)
		}
		d.follow(false)
		if got := h.take(); got != step.want {
			t.Errorf("step %d:\n got %s\nwant %s", i, got, step.want)
		}
	}
	if l.layer() != stage.Page || len(l.Snapshot().Stage.Open) != 2 {
		t.Error("they should still be open, behind the home screen")
	}
	if err := l.Reduce("none"); err == nil {
		t.Error("put away what is not open")
	}
}

// A game may go over the small picture, which has not moved.
func TestCornerStaysAbove(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	l.arrange(func(s *stage.Stage) { s.Full("youtube"); s.ToCorner("youtube"); s.Full("steam") })
	d.follow(false)
	h.take()
	if d.follow(true); !strings.Contains(h.take(), "keep youtube") {
		t.Error("over an application, the corner may stay hidden")
	}
	h.strayed = "youtube"
	if d.follow(true); !strings.Contains(h.take(), "youtube bottom-right, steam full") {
		t.Error("one that moved is not put back")
	}
	l.LayerReady(stage.Home)
	l.goHome()
	d.follow(false)
	h.take()
	if d.follow(true); strings.Contains(h.take(), "keep") {
		t.Error("the page decides what goes over it")
	}
}

func TestHomeAfterSteam(t *testing.T) {
	l := testLauncher(t)
	open := func(id string) { l.arrange(func(s *stage.Stage) { s.Full(id) }) }
	open("jellyfin")
	open("steam")
	l.appClosed("steam", true)
	if l.layer() != stage.Page {
		t.Errorf("the screen went to another application: %q", l.layer())
	}
	open("steam")
	open("jellyfin")
	l.appClosed("steam", false)
	if l.layer() != stage.App {
		t.Errorf("a film was left for the home screen: %q", l.layer())
	}
}

func TestHoldHome(t *testing.T) {
	l := testLauncher(t)
	l.holdHome()
	l.holdHome()
	if s := l.Snapshot(); s.Stage.Layer != stage.Switcher || len(s.Stage.Open) != 0 {
		t.Errorf("nothing is open: %q, %v", s.Stage.Layer, s.Stage.Open)
	}
	for name, leave := range map[string]func(){"Back": l.ReturnToApp, "Home": l.goHome, "Power": func() { l.togglePower(); l.togglePower() }} {
		l.holdHome()
		leave()
		if l.layer() != stage.Page {
			t.Errorf("%s from the empty list: %q", name, l.layer())
		}
	}
	l.setScreen(screenSettings)
	l.holdHome()
	if s := l.Snapshot(); s.Stage.Layer != stage.Switcher || s.Screen != screenHome {
		t.Errorf("from the settings, nothing open: %q, %q", s.Stage.Layer, s.Screen)
	}
	l.arrange(func(s *stage.Stage) { s.Leave(); s.ToCorner("c") })
	for name, leave := range map[string]func(){"Back": l.ReturnToApp, "Home": l.goHome} {
		l.holdHome()
		if s := l.Snapshot(); s.Stage.Layer != stage.Switcher || len(s.Stage.Open) != 1 || !s.Stage.Open[0].Heard {
			t.Errorf("only a corner: %q, %+v", s.Stage.Layer, s.Stage.Open)
		}
		leave()
		if s := l.Snapshot(); s.Stage.Layer != stage.Page || !s.Stage.Open[0].Heard {
			t.Errorf("%s from the list: %q, %+v", name, s.Stage.Layer, s.Stage.Open)
		}
	}
	l.holdHome()
	l.appClosed("c", true)
	if l.layer() != stage.Page {
		t.Errorf("the last one closed: %q", l.layer())
	}
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	for name, from := range map[string]func(){
		"the application": func() {},
		"the list":        l.holdHome,
		"the home screen": l.goHome,
		"behind the page": func() { l.goHome(); l.goHome() },
		"the menu":        l.togglePower,
		"the settings":    func() { l.goHome(); l.goHome(); l.setScreen(screenSettings) },
	} {
		l.ReturnToApp()
		from()
		l.holdHome()
		if s := l.Snapshot(); s.Stage.Layer != stage.Switcher || s.Menu.Open || s.Screen != screenHome {
			t.Errorf("from %s: layer %q, menu %v, screen %q", name, s.Stage.Layer, s.Menu.Open, s.Screen)
		}
	}
}

// Over the page, which is opaque, the small picture stays above it.
func TestListOverPage(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	l.arrange(func(s *stage.Stage) { s.ToCorner("a") })
	d.follow(false)
	h.take()
	l.LayerReady(stage.Switcher)
	l.holdHome()
	l.comeForward()
	d.follow(false)
	if got := h.take(); got != "raise, top a" {
		t.Errorf("list: %s", got)
	}
	l.LayerReady(stage.Page)
	l.ReturnToApp()
	d.follow(false)
	if got := h.take(); got != "top a" {
		t.Errorf("back: %s", got)
	}
}

func TestStrayedCorner(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	l.arrange(func(s *stage.Stage) { s.Full("a"); s.Full("b"); s.ToCorner("a") })
	d.follow(false)
	h.take()
	h.strayed = "b" // the main one is left alone
	d.follow(true)
	if got := h.take(); strings.Contains(got, "bottom") {
		t.Errorf("moved: %s", got)
	}
	h.strayed = "a"
	d.follow(true)
	if got := h.take(); !strings.Contains(got, "a bottom-right") {
		t.Errorf("not put back: %s", got)
	}
}

func TestTransparency(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	choose := func(value string) {
		if err := l.SetOption("transparency", value); err != nil {
			t.Error(err)
		}
	}
	faded := func() string {
		h.done = nil
		d.follow(false)
		return strings.Join(slices.DeleteFunc(h.done, func(s string) bool { return !strings.Contains(s, "through") }), ", ")
	}
	for i, step := range []struct {
		do   func()
		want string
	}{
		{func() { l.arrange(func(s *stage.Stage) { s.Full("a"); s.Full("b"); s.ToCorner("a") }) }, ""},
		{func() { choose("30") }, "a corner=true through=30"},
		{func() {}, ""},
		{func() { choose("50") }, "a corner=true through=50"},
		{func() { _ = l.SwitchTo("a") }, "a corner=false through=50, b corner=true through=50"},
		// The player shows small pictures in full screen too.
		{func() { l.arrange(func(s *stage.Stage) { s.Full(playerID) }) }, playerID + " corner=false through=50"},
	} {
		step.do()
		if got := faded(); got != step.want {
			t.Errorf("step %d:\n got %s\nwant %s", i, got, step.want)
		}
	}
	if l.SetOption("transparency", "x") == nil {
		t.Error("accepted what is not a number")
	}
	if saved, err := config.LoadLauncher(l.configPath); err != nil || saved.UI.Transparency != 50 {
		t.Errorf("saved %+v, %v", saved.UI, err)
	}
}

func TestLateVideo(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	d.follow(false)
	l.arrange((*stage.Stage).Leave)
	l.LayerReady(stage.Page)
	d.follow(false)
	h.playing["a"] = true // the video that was chosen starts only now
	d.follow(true)
	if h.playing["a"] {
		t.Error("plays behind the page")
	}
	h.take()
	l.ReturnToApp() // not from the page
	if l.layer() != stage.Page {
		t.Error("left the page")
	}
	_ = l.SwitchTo("a")
	d.follow(false)
	if !h.playing["a"] {
		t.Error("did not go on")
	}
}

func TestSoundGoesOn(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{"a": true}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	heard := func() string {
		d.follow(false)
		var ids []string
		for _, o := range l.Snapshot().Stage.Open {
			if o.Heard {
				ids = append(ids, o.ID+" "+string(o.Mode))
			}
		}
		if !h.playing["a"] {
			ids = append(ids, "a paused")
		}
		return strings.Join(ids, ", ")
	}
	full := func(id string) func() { return func() { l.arrange(func(s *stage.Stage) { s.Full(id) }) } }
	for i, step := range []struct {
		do   func()
		want string
	}{
		{full("a"), "a main"},
		{l.goHome, "a main"},
		{func() { l.LayerReady(stage.Page); _ = l.Show(screenNews) }, "a behind"},
		{func() { _ = l.Show(screenAssistant) }, "a behind"},
		{l.goHome, "a behind"},
		{full(browserID), browserID + " main, a behind"},
		{d.listen, browserID + " main, a behind"},
		{func() { h.sound = true; d.listen() }, browserID + " main, a behind"}, // a click
		{d.listen, browserID + " main, a paused"},
		{full("a"), "a main"},
		{func() { _ = l.Show(screenNews); l.CloseScreen() }, "a behind"},
		{l.goHome, "a paused"},
	} {
		step.do()
		if got := heard(); got != step.want {
			t.Errorf("step %d: got %s, want %s", i, got, step.want)
		}
	}
	if err := l.PlayRadio("fip"); err != nil {
		t.Fatal(err)
	}
	h.sound = false
	full(browserID)()
	if d.listen(); !l.radio.Playing() {
		t.Error("the browser stops the radio without a sound")
	}
	h.sound = true
	d.listen()
	if d.listen(); l.radio.Playing() {
		t.Error("the radio plays over a page")
	}
}

func TestSpeaking(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{"a": true}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	d.follow(false)
	h.take()
	done := make(chan struct{})
	l.speaking(done)
	d.follow(false)
	if got := h.take(); got != "a muted=true" {
		t.Errorf("speaking: %s", got)
	}
	for len(l.multi.wake) > 0 {
		<-l.multi.wake
	}
	close(done)
	<-l.multi.wake
	d.follow(false)
	if got := h.take(); got != "a muted=false" {
		t.Errorf("silent again: %s", got)
	}
}

func TestUndoAndPending(t *testing.T) {
	l := testLauncher(t)
	for _, id := range []string{"a", playerID} {
		l.arrange(func(s *stage.Stage) { s.Full(id) })
	}
	if err := l.PutInCorner(playerID); err != nil || l.Snapshot().Stage.Undo == nil {
		t.Fatalf("%+v, %v", l.Snapshot().Stage, err)
	}
	view := l.Snapshot().Stage
	twitch := slices.IndexFunc(view.Open, func(o OpenApp) bool { return o.ID == playerID && o.Name == "Twitch" && o.App != playerID })
	if view.Layer != stage.App || view.Open[0].ID != "a" || twitch != 1 || view.Open[1].Mode != stage.Corner {
		t.Errorf("%+v", view)
	}
	l.Undo()
	if view := l.Snapshot().Stage; view.Undo != nil || view.Open[0].ID != playerID || view.Open[1].Mode != stage.Paused {
		t.Errorf("not taken back: %+v", view)
	}
	if err := l.Soon("close", "a"); err != nil || l.Snapshot().Stage.Pending == nil {
		t.Fatalf("%+v, %v", l.Snapshot().Stage, err)
	}
	l.CancelPending()
	if l.Snapshot().Stage.Pending != nil {
		t.Error("still pending")
	}
	if l.Soon("close", "x") == nil || l.Soon("open", "x") == nil || l.Soon("x", "a") == nil || l.SwitchTo("x") == nil ||
		l.PutInCorner("x") == nil || l.CloseApp("x") == nil || l.MoveCorner("full") == nil {
		t.Error("accepted something unknown")
	}
}

func TestPowerMenuOverApp(t *testing.T) {
	l := testLauncher(t)
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	l.togglePower()
	if s := l.Snapshot(); !s.Menu.Open || s.Stage.Layer != stage.Menu || !s.Stage.Open[0].Heard {
		t.Errorf("%+v", s.Stage)
	}
	l.togglePower()
	if s := l.Snapshot(); s.Menu.Open || s.Stage.Layer != stage.App {
		t.Errorf("%+v", s.Stage)
	}
	l.togglePower()
	if err := l.Show(screenSettings); err != nil || l.Snapshot().Menu.Open || l.layer() != stage.Menu {
		t.Errorf("settings: %+v, %v", l.Snapshot().Stage, err)
	}
	l.CloseScreen()
	if l.layer() != stage.App || l.Snapshot().Screen != screenHome {
		t.Errorf("settings closed: %+v", l.Snapshot().Stage)
	}
	_ = l.Show(screenPhone)
	l.togglePower()
	if s := l.Snapshot(); !s.Menu.Open || s.Screen != screenHome || s.Stage.Layer != stage.Menu {
		t.Errorf("menu over the phone screen: %+v", s.Stage)
	}
	if err := l.Show(screenServer); err != nil || l.layer() != stage.Page {
		t.Errorf("a whole screen: %+v, %v", l.Snapshot().Stage, err)
	}
}

// Our programs may be moved by Wails after they show: they fill the screen again.
func TestStrayedPlayer(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	l.arrange(func(s *stage.Stage) { s.Full(playerID) })
	d.follow(false)
	placed := func() bool { return strings.Contains(h.take(), playerID+" full") }
	placed()
	if d.follow(true); placed() {
		t.Error("moved without a reason")
	}
	for i := range mostTries + 2 {
		h.strayed = playerID
		if d.follow(true); placed() != (i < mostTries) {
			t.Errorf("time %d: placed %v", i, i >= mostTries)
		}
	}
	d.follow(true)
	h.strayed = playerID
	if d.follow(true); !placed() {
		t.Error("given up for good")
	}
}

// The radio pauses the small picture, which plays again once chosen.
func TestRadioOverCorner(t *testing.T) {
	l := testLauncher(t)
	h := &fakeHands{playing: map[string]bool{}}
	d := &director{l: l, hands: h, apps: make(map[string]*shown)}
	l.arrange(func(s *stage.Stage) { s.Full(playerID); s.Leave(); s.ToCorner(playerID) })
	d.follow(false)
	if err := l.PlayRadio("fip"); err != nil {
		t.Fatal(err)
	}
	h.take()
	if d.follow(false); strings.Contains(h.take(), "resume") {
		t.Error("plays with the radio")
	}
	_ = l.SwitchTo(playerID)
	if d.follow(false); strings.Count(h.take(), "resume "+playerID) != 1 {
		t.Error("stays paused")
	}
	if d.follow(true); strings.Contains(h.take(), "resume") {
		t.Error("resumed again")
	}
}
