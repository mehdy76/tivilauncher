package main

import (
	"encoding/json"
	"slices"

	"tivilauncher/internal/games"
	"tivilauncher/internal/phone"
	"tivilauncher/internal/power"
	"tivilauncher/internal/stage"
)

// gameShown tells whether the screen of the games is in front, without the Power menu.
func (l *Launcher) gameShown() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.screen == games.ID && l.multi.stage.Layer() == stage.Page && !l.menu.Open
}

// phonePlay passes on what a phone does to the page, which plays. A game that is chosen
// opens the screen first.
func (l *Launcher) phonePlay(p phone.Play) error {
	switch p.Do {
	case phone.PlayJoin, phone.PlayLeave, phone.PlayUp: // always, or the page would keep them
	case phone.PlayChoose:
		if !slices.Contains(games.IDs, p.What) {
			return errNotForPhones
		}
		if l.updating() {
			return errBusy
		}
		if !l.gameShown() {
			l.makeWay()
			if err := l.Show(games.ID); err != nil {
				return err
			}
		}
		power.StayOn()
	default:
		if l.updating() || !l.gameShown() {
			return errBusy
		}
		power.StayOn() // Windows sees no key
	}
	l.tell("play", p)
	return nil
}

// ShownGame is told by the page: what it plays, for the phones, or null.
func (l *Launcher) ShownGame(game json.RawMessage) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.game = slices.Clone(game)
}

func (l *Launcher) phoneGame() any {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.game) == 0 {
		return nil
	}
	return l.game
}
