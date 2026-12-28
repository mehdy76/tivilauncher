package main

import (
	"log/slog"
	"testing"

	"tivilauncher/internal/config"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/voice"
)

func TestRadioGivesWay(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	l.emit = func(Snapshot) {}
	play := func() {
		t.Helper()
		if err := l.PlayRadio("fip"); err != nil {
			t.Fatal(err)
		}
	}
	play()
	// The screens of the launcher leave it alone, and so does the home screen.
	if err := l.Show(screenNews); err != nil {
		t.Fatal(err)
	}
	l.CloseScreen()
	if got := l.Snapshot().Radio.Playing; got != "fip" {
		t.Fatalf("playing %q", got)
	}
	l.arrange(func(s *stage.Stage) { s.Full("jellyfin") })
	if l.radio.Playing() {
		t.Error("an application takes the screen")
	}
	play()
	if l.layer() != stage.Page {
		t.Error("the application is left")
	}
	l.arrange(func(s *stage.Stage) { s.Return() })
	if l.radio.Playing() {
		t.Error("back to the application")
	}
	l.arrange(func(s *stage.Stage) { s.Leave() })
	play()
	l.arrange(func(s *stage.Stage) { s.ToCorner("jellyfin") })
	if l.radio.Playing() {
		t.Error("an application put in the corner")
	}
	play()
	if done, err := l.Control("pause"); !done || err != nil || l.radio.Playing() {
		t.Error("pause, aloud")
	}
	want := voice.Intent{Kind: voice.Radio, Text: "franceinter"}
	if got := l.understand("mets France Inter"); got != want {
		t.Errorf("understood %+v", got)
	}
}
