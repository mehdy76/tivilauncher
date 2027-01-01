package phone

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// Seats is how many phones can play together.
const Seats = 4

// What a phone does in the games of the TV.
const (
	PlayJoin   = "join"
	PlayLeave  = "leave" // it lets go of everything
	PlayDown   = "down"
	PlayUp     = "up"
	PlayChoose = "choose"
)

// Play is one thing that a phone does in a game.
type Play struct {
	Player int    `json:"player"` // from 1
	Do     string `json:"do"`
	What   string `json:"what"` // a button, or the game to start
	// Players are all those there now, this one included unless it leaves.
	Players []int `json:"players"`
}

// PlayButtons are those of the pad of a phone.
var PlayButtons = []string{"up", "down", "left", "right", "ok", "back"}

const (
	maxPlay   = 64 // bytes
	playDelay = 100 * time.Millisecond
	// playAlive is how often a phone must show that it is still there.
	playAlive = 5 * time.Second
)

var (
	errPlay  = errors.New("not something to play")
	gameName = regexp.MustCompile(`^[a-z]{1,16}$`)
)

func parsePlay(data []byte) (Play, error) {
	var said struct {
		Do   string `json:"do"`
		What string `json:"what"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&said); err != nil {
		return Play{}, err
	}
	switch said.Do {
	case PlayDown, PlayUp:
		if !slices.Contains(PlayButtons, said.What) {
			return Play{}, errPlay
		}
	case PlayChoose:
		if !gameName.MatchString(said.What) {
			return Play{}, errPlay
		}
	default:
		return Play{}, errPlay
	}
	return Play{Do: said.Do, What: said.What}, nil
}

// table is where the players sit. What they do is told in order.
type table struct {
	mu    sync.Mutex
	taken [Seats]bool
}

func (t *table) players() []int {
	players := []int{}
	for i, taken := range t.taken {
		if taken {
			players = append(players, i+1)
		}
	}
	return players
}

// sit gives the first free seat, or 0.
func (t *table) sit(tell func(Play) error) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	i := slices.Index(t.taken[:], false)
	if i < 0 {
		return 0
	}
	t.taken[i] = true
	_ = tell(Play{Player: i + 1, Do: PlayJoin, Players: t.players()})
	return i + 1
}

func (t *table) leave(player int, tell func(Play) error) {
	if player == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.taken[player-1] = false
	_ = tell(Play{Player: player, Do: PlayLeave, Players: t.players()})
}

func (t *table) say(p Play, tell func(Play) error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	p.Players = t.players()
	// Refused for now, as while the launcher updates: the next one may pass.
	_ = tell(p)
}

// play makes a pad of a phone until it leaves, and tells it what the TV plays.
func (s *Service) play(w http.ResponseWriter, r *http.Request) {
	// Accept refuses another origin.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(maxPlay)
	player := s.table.sit(s.host.Play)
	defer func() { s.table.leave(player, s.host.Play) }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.tellPlayer(ctx, conn, r, player)
	for {
		kind, data, err := conn.Read(ctx)
		// The phone may be forgotten meanwhile.
		if err != nil || kind != websocket.MessageText || !s.allowed(r) {
			return
		}
		p, err := parsePlay(data)
		if err != nil {
			return
		}
		if p.Player = player; player > 0 {
			s.table.say(p, s.host.Play)
		}
	}
}

// tellPlayer hangs up when the phone does not answer any more, or is forgotten.
func (s *Service) tellPlayer(ctx context.Context, conn *websocket.Conn, r *http.Request, player int) {
	defer func() { _ = conn.CloseNow() }()
	ticker := time.NewTicker(playDelay)
	defer ticker.Stop()
	var sent []byte
	alive := time.Now()
	for s.allowed(r) {
		next, err := json.Marshal(map[string]any{"player": player, "game": s.host.Game()})
		if err != nil {
			s.log.Error("cannot tell a player about the game", "error", err)
			return
		}
		limit, done := context.WithTimeout(ctx, playAlive)
		if !bytes.Equal(next, sent) {
			sent, err = next, conn.Write(limit, websocket.MessageText, next)
		} else if time.Since(alive) >= playAlive {
			alive, err = time.Now(), conn.Ping(limit)
		}
		done()
		if err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
