package games

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"tivilauncher/internal/module"
)

func TestTheBestScoreStays(t *testing.T) {
	var saved module.Settings = &Settings{}
	saves := 0
	s := Module.New(module.Host{
		Settings: func() module.Settings { return saved },
		Save:     func(next module.Settings) { saved, saves = next, saves+1 },
	})
	score := func(argument string) error {
		_, err := s.Call(t.Context(), "score", json.RawMessage(argument))
		return err
	}
	for _, argument := range []string{`{"game":"snake","score":12}`, `{"game":"snake","score":7}`, `{"game":"snake","score":0}`, `{"game":"blocks","score":900}`} {
		if err := score(argument); err != nil {
			t.Errorf("%s: %v", argument, err)
		}
	}
	got, err := json.Marshal(s.State())
	if err != nil || string(got) != `{"best":{"blocks":900,"snake":12}}` || saves != 2 {
		t.Errorf("%s after %d saves, %v", got, saves, err)
	}
	for _, argument := range []string{`{"game":"chess","score":1}`, `{"game":"snake","score":99999999}`, `[]`} {
		if score(argument) == nil {
			t.Errorf("accepted %s", argument)
		}
	}
	if _, err := s.Call(t.Context(), "reset", nil); err == nil || saves != 2 {
		t.Error("another method did something")
	}
}

func TestWhichGameIsAsked(t *testing.T) {
	if len(names) != len(IDs) {
		t.Fatal("a game has no name")
	}
	for said, want := range map[string]int{"snake": 1, "2048": 5, "jeux": 0} {
		if got := asked([]string{"lance", said}, time.Time{}); got != want {
			t.Errorf("%s: %d", said, got)
		}
	}
	for i, id := range IDs {
		if slices.Index(IDs, id) != i {
			t.Errorf("%s is there twice", id)
		}
	}
}
