package main

import (
	"os"
	"testing"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/twitch"
)

func TestLives(t *testing.T) {
	l := testLauncher(t)
	read := func() string {
		data, err := os.ReadFile(l.livesFile)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	l.twitchChanged()
	if got := read(); got != "[]" {
		t.Errorf("signed out: %s", got)
	}
	// What did not change is not written again.
	if err := os.Remove(l.livesFile); err != nil {
		t.Fatal(err)
	}
	l.twitchChanged()
	if _, err := os.Stat(l.livesFile); err == nil {
		t.Error("written twice")
	}
	lives := twitch.Lives([]twitch.Stream{{Login: "someone", Name: "Someone", Viewers: 3}})
	if len(lives) != 1 || lives[0] != (twitch.Live{Login: "someone", Name: "Someone", Viewers: 3}) {
		t.Errorf("lives = %+v", lives)
	}
}

func TestPlayAgain(t *testing.T) {
	l := testLauncher(t)
	// Its window is gone, but the launcher was not told yet: it must start again.
	l.arrange(func(s *stage.Stage) { s.Full(playerID) })
	if err := l.Play("channel", "someone"); err != nil {
		t.Fatal(err)
	}
	if l.isOpen(playerID) {
		t.Error("still taken for open")
	}
	states := l.apps.States()
	if i := len(states); i == 0 {
		t.Error("nothing starts")
	}
	for _, s := range states {
		if s.ID == playerID && s.Status == apps.StatusIdle {
			t.Error("the player does not start")
		}
	}
	l.apps.Close(playerID)
	for _, login := range []string{"--evil", "", "Some One"} {
		if l.PlayBeside(login) == nil {
			t.Errorf("played %q", login)
		}
	}
}

func TestAddStream(t *testing.T) {
	l := testLauncher(t)
	expect := func(what, stageIs string, adding bool) {
		t.Helper()
		l.mu.Lock()
		s := &l.multi.stage
		got := string(s.Layer()) + ":" + s.Main() + "/" + s.Corner()
		l.mu.Unlock()
		if got != stageIs || l.Snapshot().Twitch.Adding != adding {
			t.Errorf("%s: %s, adding %v", what, got, !adding)
		}
	}
	l.addStream()
	expect("no player", ":/", false)
	l.arrange(func(s *stage.Stage) { s.Full("youtube"); s.Full(playerID); s.ToCorner("youtube") })
	l.addStream()
	expect("the player goes on in the corner", ":/"+playerID, true)
	if got := l.Snapshot().Screen; got != screenTwitch {
		t.Errorf("screen %q", got)
	}
	l.addStream()
	expect("asked twice", ":/"+playerID, true)
	l.ReturnToApp()
	expect("nothing chosen", "app:"+playerID+"/youtube", false)
	l.addStream()
	l.goHome()
	expect("Home", ":/"+playerID, false)
	l.ReturnToApp()
	expect("nothing to go back to", ":/"+playerID, false)
}
