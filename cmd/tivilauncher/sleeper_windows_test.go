package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"tivilauncher/internal/stage"
)

func TestScreenOffAndBlack(t *testing.T) {
	l := testLauncher(t)
	off := make(chan bool, 1)
	l.screenOff = func() error { off <- true; return errors.New("the TV stays on") }
	l.arrange(func(s *stage.Stage) { s.Full("a") })
	black := Menu{Open: true, Black: true}
	for _, action := range []string{"black", "screenoff"} {
		l.togglePower()
		if err := l.Power(action); err != nil || l.Snapshot().Menu != black || l.layer() != stage.Menu {
			t.Errorf("%s: %+v on %q, %v", action, l.Snapshot().Menu, l.layer(), err)
		}
		if action == "screenoff" {
			<-off
		}
		l.CloseMenu()
		if l.Snapshot().Menu.Open || l.layer() != stage.App {
			t.Errorf("%s: not back to the application", action)
		}
	}
	if len(off) != 0 {
		t.Error("black turned the screen off")
	}
}

// The PC of these tests never sleeps: suspend is the fake one.
func TestSleepFromTheMenuAndTheTimer(t *testing.T) {
	l := testLauncher(t)
	var done []string
	l.pauseAll = func() { done = append(done, "pause") }
	l.suspend = func() error { done = append(done, "sleep"); return nil }
	if err := l.SetSleepTimer(30); err != nil || l.Snapshot().Sleep.Minutes != 30 {
		t.Fatalf("timer = %+v, %v", l.Snapshot().Sleep, err)
	}
	l.togglePower()
	if err := l.Power("sleep"); err != nil || len(done) != 2 || done[0] != "pause" || done[1] != "sleep" {
		t.Fatalf("menu: %v, %v", done, err)
	}
	if s := l.Snapshot(); s.Sleep.Minutes != 0 || s.Menu.Open {
		t.Errorf("after waking: %+v, menu %+v", s.Sleep, s.Menu)
	}
	done = nil
	l.sleepAtEnd()
	if len(done) != 2 || l.layer() != stage.Page {
		t.Errorf("end of the timer: %v on %q", done, l.layer())
	}
	l.suspend = func() error { return errors.New("refused") }
	l.sleepAtEnd()
	if menu := l.Snapshot().Menu; !menu.Open || !menu.Failed {
		t.Errorf("a refusal is not told: %+v", menu)
	}
}

// Without main, a launcher cannot sleep the PC.
func TestSleepIsNotWiredByDefault(t *testing.T) {
	if testLauncher(t).suspend() == nil {
		t.Fatal("this launcher can sleep the PC")
	}
}

func TestSleepWarningOverAnApplication(t *testing.T) {
	l := testLauncher(t)
	l.arrange(func(s *stage.Stage) { s.Full("youtube") })
	if err := l.SetSleepTimer(1); err != nil {
		t.Fatal(err)
	}
	if !l.Snapshot().Sleep.Warning || l.layer() != stage.Card {
		t.Fatalf("notice on %q: %+v", l.layer(), l.Snapshot().Sleep)
	}
	l.HideSleepWarning()
	if l.layer() != stage.App || l.Snapshot().Sleep.Warning || l.Snapshot().Sleep.Minutes != 1 {
		t.Errorf("closed: %q %+v", l.layer(), l.Snapshot().Sleep)
	}
}

func TestCloseAppsFromTheMenu(t *testing.T) {
	l := testLauncher(t)
	closed := make(chan string, 8)
	l.finish = func(id string) {
		l.appClosed(id, true)
		closed <- id
	}
	take := func(n int) []string {
		var ids []string
		for range n {
			select {
			case id := <-closed:
				ids = append(ids, id)
			case <-time.After(5 * time.Second):
				t.Fatalf("only %v closed", ids)
			}
		}
		slices.Sort(ids)
		return ids
	}
	open := func(corner, main string) {
		l.arrange(func(s *stage.Stage) { s.Add("c"); s.Full(corner); s.ToCorner(corner); s.Full(main) })
		l.togglePower()
		if err := l.Power("closeapps"); err != nil {
			t.Fatal(err)
		}
		if s := l.Snapshot(); s.Menu.Open || s.Screen != screenHome || s.Stage.Layer != stage.Page {
			t.Errorf("not on the home screen: %+v", s.Stage)
		}
	}

	open("a", "b")
	if ids := take(3); !slices.Equal(ids, []string{"a", "b", "c"}) {
		t.Errorf("closed %v", ids)
	}
	if left := l.Snapshot().Stage.Open; len(left) != 0 {
		t.Errorf("left open: %+v", left)
	}

	// Steam stays, silent, wherever it was.
	for _, places := range [][2]string{{"a", "steam"}, {"steam", "a"}} {
		open(places[0], places[1])
		if ids := take(2); !slices.Equal(ids, []string{"a", "c"}) {
			t.Errorf("%v: closed %v", places, ids)
		}
		left := l.Snapshot().Stage.Open
		if len(left) != 1 || left[0].ID != "steam" || left[0].Mode != stage.Paused || left[0].Heard {
			t.Errorf("%v: left open: %+v", places, left)
		}
		l.appClosed("steam", true)
	}
}
