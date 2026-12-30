package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"tivilauncher/internal/cast"
	"tivilauncher/internal/config"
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
		{"shortcuts", "false", func(c config.Launcher) bool { return c.ShortcutsOff && !l.Snapshot().Settings.Shortcuts }},
		{"shortcuts", "true", func(c config.Launcher) bool { return !c.ShortcutsOff && l.Snapshot().Settings.Shortcuts }},
	} {
		if err := l.SetOption(step.name, step.value); err != nil {
			t.Fatal(err)
		}
		if saved, err := config.LoadLauncher(at.config); err != nil || !step.saved(saved) {
			t.Errorf("%s = %s was not saved: %v", step.name, step.value, err)
		}
	}
}
