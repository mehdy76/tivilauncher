// Package games keeps the best scores of the small games of the TV. The page plays them,
// with the remote or with up to four phones.
package games

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"tivilauncher/internal/module"
)

// ID names the module, and its screen.
const ID = "games"

// IDs are those of the games. The page has the same, in the same order.
var IDs = []string{"snake", "pong", "bricks", "blocks", "numbers"}

// names are the words that ask for each game, in the order of IDs.
var names = [][]string{
	{"snake", "serpent", "serpents"}, {"pong"}, {"briques", "brique", "bricks"}, {"blocs", "bloc", "blocks", "tetris"}, {"2048"},
}

// maxScore is more than anybody will get.
const maxScore = 10_000_000

// Module is the games, for the core. Phones play through a connection of their own.
var Module = module.Module{
	ID: ID, Name: "Jeux", Hue: 275,
	Settings: func() module.Settings { return &Settings{} },
	Orders: []module.Order{{
		Groups: [][]string{append(strings.Fields("jeu jeux games game"), slices.Concat(names...)...)},
		Fillers: strings.Fields("ouvre ouvrir lance lancer mets montre affiche voir va vas sur dans a au aux mes les la le l des de du d " +
			"un une mini petit petits moi on je nous veux joue jouer jouons casse partie open show play start me my the of go to let s"),
		Number: asked,
	}},
	New: func(host module.Host) module.Service { return &service{host: host} },
}

// asked is which game was named, from 1, or 0.
func asked(said []string, _ time.Time) int {
	for i, words := range names {
		if slices.ContainsFunc(said, func(w string) bool { return slices.Contains(words, w) }) {
			return i + 1
		}
	}
	return 0
}

// Settings are the best scores, by game.
type Settings struct {
	Best map[string]int `json:"best,omitempty"`
}

// Validate implements module.Settings.
func (s *Settings) Validate() error {
	for id, score := range s.Best {
		if !slices.Contains(IDs, id) || score < 0 || score > maxScore {
			return errors.New("best: expected the scores of the games")
		}
	}
	return nil
}

type service struct {
	host   module.Host
	saving sync.Mutex
}

func (*service) Run(ctx context.Context) { <-ctx.Done() }

// State is what the page shows.
type State struct {
	Best map[string]int `json:"best"`
}

func (s *service) best() map[string]int {
	best := make(map[string]int)
	if saved, ok := s.host.Settings().(*Settings); ok {
		maps.Copy(best, saved.Best)
	}
	return best
}

func (s *service) State() any { return State{s.best()} }

func (*service) Tool(string) module.Tool { return module.Tool{} }

// Call has one method, "score": the end of a game.
func (s *service) Call(_ context.Context, method string, argument json.RawMessage) (any, error) {
	if method != "score" {
		return nil, fmt.Errorf("games: unknown method %q", method)
	}
	var a struct {
		Game  string `json:"game"`
		Score int    `json:"score"`
	}
	if err := json.Unmarshal(argument, &a); err != nil {
		return nil, err
	}
	s.saving.Lock()
	defer s.saving.Unlock()
	best := s.best()
	if a.Score <= best[a.Game] {
		return nil, nil
	}
	best[a.Game] = a.Score
	next := &Settings{Best: best}
	if err := next.Validate(); err != nil {
		return nil, err
	}
	s.host.Save(next)
	return nil, nil
}
