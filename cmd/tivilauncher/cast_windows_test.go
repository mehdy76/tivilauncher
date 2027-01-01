package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"tivilauncher/internal/cast"
	"tivilauncher/internal/config"
	"tivilauncher/internal/firewall"
	"tivilauncher/internal/phone"
	"tivilauncher/internal/stage"
)

func TestAirPlayIsDownloadedOnce(t *testing.T) {
	l := testLauncher(t)
	there, allowed := false, make(chan string, 4)
	result := make(chan error, 1)
	l.cast.installed = func() bool { return there }
	l.cast.allow = func(receiver string) error { allowed <- receiver; return errors.New("refused") }
	l.cast.install = func(ctx context.Context, progress func(done, total int64)) error {
		progress(1, 2)
		select {
		case err := <-result:
			there = err == nil
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	view := func() CastReceiver { return l.Snapshot().Cast.AirPlay }
	set := func(value string) {
		t.Helper()
		if err := l.SetOption("airplay", value); err != nil {
			t.Fatal(err)
		}
	}

	set("true")
	eventually(t, "the download", func() bool { v := view(); return v.On && v.Status == castDownloading && v.Percent == 50 })
	set("false")
	if v := view(); v != (CastReceiver{Asks: true}) {
		t.Errorf("given up: %+v", v)
	}
	set("true")
	result <- errors.New("no")
	eventually(t, "the failure", func() bool { v := view(); return v.Status == castMissing && v.Reason == problemOther })
	set("false")
	set("true")
	result <- nil
	if receiver := <-allowed; receiver != l.cast.exe {
		t.Errorf("let in: %s", receiver)
	}
	eventually(t, "the end of the download", func() bool { return view().Status == "" })
	set("false")
	set("true") // it is there: nothing to download
	<-allowed
	if v := view(); v.Status == castDownloading {
		t.Error("downloaded again")
	}
}

func TestCastCode(t *testing.T) {
	l := testLauncher(t)
	code := func() string { return l.Snapshot().Cast.Miracast.Code }
	l.castTell(t, cast.State{Status: cast.Waiting})
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	l.castTell(t, cast.State{Status: cast.Asking, Code: "12345678"})
	if l.layer() != stage.Card || code() != "12345678" {
		t.Errorf("layer %q, code %q", l.layer(), code())
	}
	l.HideCastCode()
	if l.layer() != stage.App || code() != "" {
		t.Errorf("closed: layer %q, code %q", l.layer(), code())
	}
	l.castTell(t, cast.State{Status: cast.Asking, Code: "87654321"})
	if code() != "87654321" {
		t.Error("another code does not show")
	}
	l.castTell(t, cast.State{Status: cast.Waiting})
	if l.layer() != stage.App {
		t.Errorf("typed: layer %q", l.layer())
	}
}

// castTell makes the receiver of Miracast say something.
func (l *Launcher) castTell(t *testing.T, s cast.State) {
	t.Helper()
	l.cast.miracast.Say(s)
}

func TestPlaceCast(t *testing.T) {
	l := testLauncher(t)
	l.placeCast(airplayID)
	if view := l.Snapshot().Stage; l.layer() != stage.App || len(view.Open) != 1 || view.Open[0].Name != "AirPlay" {
		t.Errorf("over the page: %q, %+v", l.layer(), view.Open)
	}
}

func TestForgetCast(t *testing.T) {
	l := testLauncher(t)
	if err := os.WriteFile(l.cast.register, []byte("a phone"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time, there is nothing to forget
		if err := l.ForgetCast(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(l.cast.register); !os.IsNotExist(err) {
		t.Error("the devices are still known")
	}
}

func TestTilesOfReceiversTellHow(t *testing.T) {
	l := testLauncher(t)
	for _, id := range []string{airplayID, miracastID} {
		if err := l.Open(id); err != nil || l.Snapshot().Screen != id {
			t.Errorf("%s shows %q, %v", id, l.Snapshot().Screen, err)
		}
		if !slices.ContainsFunc(l.external, func(app config.App) bool { return app.ID == id && app.Exe != "" }) {
			t.Errorf("%s is not followed", id)
		}
	}
}

func TestAllowReceiverOnlyTakesOurs(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "other.exe")
	for _, path := range []string{other, filepath.Join(dir, airplayProgram)} {
		if path == other {
			if err := os.WriteFile(path, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if allowReceiver(path) == nil {
			t.Errorf("%s was let in", path)
		}
	}
	if allowReceiver(airplayProgram) == nil {
		t.Error("a path that is not whole was taken")
	}
}

func TestSwitchesAreSaved(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	l.cast.installed = func() bool { return true }
	for _, step := range []struct {
		name, value string
		saved       func(config.Launcher) bool
	}{
		{"airplay", "true", func(c config.Launcher) bool { return c.Cast.AirPlay }},
		{"miracast", "true", func(c config.Launcher) bool { return c.Cast.AirPlay && c.Cast.Miracast }},
		{"airplay", "false", func(c config.Launcher) bool { return !c.Cast.AirPlay && c.Cast.Miracast }},
		{"airplayCode", "false", func(c config.Launcher) bool { return c.Cast.AirPlayOpen && !l.Snapshot().Cast.AirPlay.Asks }},
		{"airplayCode", "true", func(c config.Launcher) bool { return !c.Cast.AirPlayOpen && l.Snapshot().Cast.AirPlay.Asks }},
		{"miracastCode", "false", func(c config.Launcher) bool { return c.Cast.MiracastOpen && !l.Snapshot().Cast.Miracast.Asks }},
		{"airplayNetwork", "Wi-Fi", func(c config.Launcher) bool {
			return c.Cast.AirPlayCard == "Wi-Fi" && l.Snapshot().Cast.Card == "Wi-Fi"
		}},
		{"airplayNetwork", "all", func(c config.Launcher) bool { return c.Cast.AirPlayCard == "" }},
		{"shortcuts", "false", func(c config.Launcher) bool { return c.ShortcutsOff && !l.Snapshot().Settings.Shortcuts }},
		{"shortcuts", "true", func(c config.Launcher) bool { return !c.ShortcutsOff && l.Snapshot().Settings.Shortcuts }},
		{"gibbon", "off", func(c config.Launcher) bool {
			return c.Gibbon == "off" && l.Snapshot().Settings.Gibbon == "off"
		}},
		{"gibbon", "sometimes", func(c config.Launcher) bool {
			return c.Gibbon == "" && l.Snapshot().Settings.Gibbon == "sometimes"
		}},
		{"scream", "off", func(c config.Launcher) bool {
			return c.Scream == "" && l.Snapshot().Settings.Scream == "off"
		}},
		{"remoteNoise", "off", func(c config.Launcher) bool {
			return c.RemoteNoise == "off" && l.Snapshot().Settings.RemoteNoise == "off"
		}},
		{"remoteNoise", "normal", func(c config.Launcher) bool {
			return c.RemoteNoise == "" && l.Snapshot().Settings.RemoteNoise == "normal"
		}},
	} {
		if err := l.SetOption(step.name, step.value); err != nil {
			t.Fatal(err)
		}
		if saved, err := config.LoadLauncher(at.config); err != nil || !step.saved(saved) {
			t.Errorf("%s = %s was not saved: %v", step.name, step.value, err)
		}
	}
}

func TestNetworkChanges(t *testing.T) {
	at := time.Unix(1000, 0)
	var n network
	look := func(after time.Duration, address string, want bool) {
		t.Helper()
		at = at.Add(after)
		got := n.changed(address, at)
		if got != want {
			t.Errorf("%q after %v: %v", address, after, got)
		}
		if got {
			n.due = time.Time{}
		}
	}
	look(0, "", false) // the PC has just started
	look(networkPoll, "", false)
	look(networkPoll, "192.168.1.2", false)
	look(networkPoll, "192.168.1.2", true)
	look(networkPoll, "192.168.1.2", false)
	look(networkPoll, "", false) // the cable
	look(networkPoll, "", false)
	look(networkPoll, "192.168.1.2", true)
	look(networkPoll, "192.168.1.3", false)
	look(networkPoll, "192.168.1.3", true)
	look(time.Hour, "192.168.1.3", false) // it slept, and the network may not be there yet
	look(networkPoll, "192.168.1.3", false)
	look(wakeTime, "192.168.1.3", true)
	look(networkPoll, "192.168.1.3", false)
}

func TestObstacleShows(t *testing.T) {
	l := testLauncher(t)
	found := firewall.Blocked
	l.cast.reach = func(string) (firewall.Obstacle, error) { return found, nil }
	l.cast.airplay.Say(cast.State{Status: cast.Waiting})
	l.lookForObstacle()
	if got := l.Snapshot().Cast.AirPlay.Reason; got != "blocked" {
		t.Errorf("%q", got)
	}
	found = firewall.Clear
	l.lookForObstacle()
	if got := l.Snapshot().Cast.AirPlay.Reason; got != "" {
		t.Errorf("%q", got)
	}
}

func TestAirPlayAddresses(t *testing.T) {
	networks := []phone.Address{{Card: "Ethernet", IP: "192.168.1.2", Used: true}, {Card: "Wi-Fi", IP: "192.168.1.3"}}
	for card, want := range map[string][]string{
		"": {"192.168.1.2", "192.168.1.3"}, "Wi-Fi": {"192.168.1.3"}, "gone": {"192.168.1.2", "192.168.1.3"},
	} {
		if got := airplayAddresses(networks, card); !slices.Equal(got, want) {
			t.Errorf("%q: %v", card, got)
		}
	}
}

func TestMusicTakesTheHomeScreen(t *testing.T) {
	const starts, picture = "ct=2 spf=352 usingScreen=0", "ct=8 spf=480 usingScreen=1"
	l := testLauncher(t)
	hears := func(line, screen string) {
		t.Helper()
		l.cast.music.Line(line)
		s := l.Snapshot()
		if s.Screen != screen || (s.Cast.Music != nil) != (line == starts) {
			t.Errorf("%s: %q, %+v", line, s.Screen, s.Cast.Music)
		}
	}
	hears(starts, screenAirPlay)
	if l.ControlMusic(cast.PressPlay) {
		t.Error("nothing tells how to control this device")
	}
	hears(picture, screenHome)

	hears(starts, screenAirPlay)
	l.CloseScreen()
	hears(starts, screenHome) // the next title does not bring it back
	hears(picture, screenHome)

	l.setScreen(screenNews)
	hears(starts, screenNews)
	hears(picture, screenNews)

	l.setScreen(screenHome)
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	hears(starts, screenHome)
	if l.layer() != stage.App {
		t.Errorf("over an application: %q", l.layer())
	}
	l.castChanged(airplayID, cast.State{Status: cast.Starting})
	if l.Snapshot().Cast.Music != nil {
		t.Error("UxPlay has ended")
	}
}

func TestMusicIsAnOpenApplication(t *testing.T) {
	l := testLauncher(t)
	l.cast.installed = func() bool { return false }
	open := func(want ...string) {
		t.Helper()
		var got []string
		for _, app := range l.Snapshot().Stage.Open {
			got = append(got, app.ID+" "+string(app.Mode))
		}
		if !slices.Equal(got, want) {
			t.Errorf("open: %q, want %q", got, want)
		}
	}
	open()
	if l.SwitchTo(airplayID) == nil {
		t.Error("nothing plays yet")
	}
	l.cast.music.Line("ct=2 spf=352")
	open("airplay main")
	l.holdHome()
	open("airplay behind")
	if l.layer() != stage.Switcher || l.Snapshot().Screen != screenHome {
		t.Errorf("the list: %q, %q", l.layer(), l.Snapshot().Screen)
	}
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	l.arrange(func(s *stage.Stage) { s.Add("b") })
	open("a main", "airplay behind", "b paused")
	if l.PutInCorner(airplayID) == nil {
		t.Error("it has no window for the corner")
	}
	if err := l.Open(airplayID); err != nil || l.layer() != stage.Page || l.Snapshot().Screen != screenAirPlay {
		t.Errorf("chosen: %v, %q, %q", err, l.layer(), l.Snapshot().Screen)
	}
	open("airplay main", "a paused", "b paused")
	if err := l.Reduce(airplayID); err != nil || l.Snapshot().Screen != screenHome {
		t.Errorf("put away: %v, %q", err, l.Snapshot().Screen)
	}
	if err := l.CloseApp(airplayID); err != nil {
		t.Error(err)
	}
	open("a paused", "b paused")
}

func TestMusicGivesWay(t *testing.T) {
	l := testLauncher(t)
	pressed := make(chan string, 4)
	l.cast.press = func(_ context.Context, button string) error { pressed <- button; return nil }
	silenced := func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.cast.silenced
	}
	quiet := func(what string) {
		t.Helper()
		select {
		case <-pressed:
			t.Errorf("%s: the music was asked to pause", what)
		case <-time.After(50 * time.Millisecond):
		}
	}
	l.arrange(func(s *stage.Stage) { s.Full("game") })
	l.cast.music.Line("ct=2 spf=352") // over the game
	l.holdHome()
	l.ReturnToApp()
	quiet("back to the game")
	l.arrange(func(s *stage.Stage) { s.ToCorner("game") })
	quiet("the game in the corner")

	l.arrange(func(s *stage.Stage) { s.Full("film") })
	if button := <-pressed; button != cast.PressPlay {
		t.Errorf("a film: %q", button)
	}
	eventually(t, "the pause", silenced)
	if err := l.SwitchTo(airplayID); err != nil {
		t.Fatal(err)
	}
	if <-pressed; silenced() {
		t.Error("it plays again")
	}
}
