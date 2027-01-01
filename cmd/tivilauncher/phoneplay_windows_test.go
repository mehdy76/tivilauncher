package main

import (
	"encoding/json"
	"testing"

	"tivilauncher/internal/games"
	"tivilauncher/internal/phone"
)

func TestPhonesPlay(t *testing.T) {
	l := testLauncher(t)
	var told []phone.Play
	l.tell = func(event string, data any) {
		if event == "play" {
			told = append(told, data.(phone.Play))
		}
	}
	press := phone.Play{Player: 1, Do: phone.PlayDown, What: "left"}
	if err := l.phonePlay(press); err == nil || len(told) != 0 {
		t.Error("a pad acts while no game shows")
	}
	if err := l.phonePlay(phone.Play{Player: 1, Do: phone.PlayChoose, What: "chess"}); err == nil || l.Snapshot().Screen != "" {
		t.Error("an unknown game opened the screen")
	}
	if err := l.phonePlay(phone.Play{Player: 1, Do: phone.PlayChoose, What: "snake"}); err != nil || l.Snapshot().Screen != games.ID {
		t.Fatalf("the screen is %q: %v", l.Snapshot().Screen, err)
	}
	if err := l.phonePlay(press); err != nil || len(told) != 2 || told[1].What != "left" {
		t.Errorf("told %v: %v", told, err)
	}
	if !l.phoneShow("").(PhoneView).Games {
		t.Error("the other phones do not know")
	}
	l.setMenu(Menu{Open: true})
	if l.phonePlay(press) == nil {
		t.Error("a pad acts under the Power menu")
	}
	// The page must always hear that a button goes up, or that a phone leaves.
	for _, do := range []string{phone.PlayUp, phone.PlayLeave} {
		if err := l.phonePlay(phone.Play{Player: 1, Do: do}); err != nil {
			t.Errorf("%s: %v", do, err)
		}
	}
}

func TestPhonesAreToldTheGame(t *testing.T) {
	l := testLauncher(t)
	told := func() string {
		data, err := json.Marshal(l.phoneGame())
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	if got := told(); got != "null" {
		t.Errorf("told %s", got)
	}
	l.ShownGame(json.RawMessage(`{"id":"pong"}`))
	if got := told(); got != `{"id":"pong"}` {
		t.Errorf("told %s", got)
	}
}
