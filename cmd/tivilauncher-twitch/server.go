package main

import (
	"bytes"
	"cmp"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"time"

	"tivilauncher/internal/atomicfile"
	"tivilauncher/internal/hints"
	"tivilauncher/internal/twitch"
)

const (
	// maxStreams is how many play at once. It is also in frontend/src/player/session.svelte.ts.
	maxStreams = 4
	maxBody    = 1 << 14
	// orderWait is how long the page waits for an order before asking again.
	orderWait = 25 * time.Second
)

// order is what a command line asks to play, exactly one thing.
type order struct {
	Kind   string `json:"kind"` // "channel", "video" or "clip"
	Value  string `json:"value"`
	Beside bool   `json:"beside"` // next to what plays, rather than instead
	// Do is for a channel that plays: "full" fills the screen with it, "close" closes
	// it, and "manage" shows the panel of the streams.
	Do string `json:"do,omitempty"`
}

func (o order) valid() bool {
	valid := map[string]func(string) bool{
		"channel": twitch.ValidLogin, "video": twitch.ValidVideo, "clip": twitch.ValidClip,
	}[o.Kind]
	return valid != nil && valid(o.Value)
}

// request is a whole command line. Only the order counts when the player runs already.
type request struct {
	order
	language, theme, highlight string
	scale                      int
	device                     string
	chat, windowed             bool
}

func parse(args []string) (request, error) {
	var r request
	flags := flag.NewFlagSet("tivilauncher-twitch", flag.ContinueOnError)
	channel := flags.String("channel", "", "channel to play live")
	video := flags.String("video", "", "identifier of a video to play")
	clip := flags.String("clip", "", "identifier of a clip to play")
	flags.BoolVar(&r.Beside, "beside", false, "play next to what a running player shows")
	flags.StringVar(&r.Do, "do", "", "full, close or manage: what to do with a channel that plays")
	flags.StringVar(&r.language, "language", "fr", "language of the messages")
	flags.StringVar(&r.theme, "theme", "velvet", "theme of the messages")
	flags.StringVar(&r.highlight, "highlight", "", "how much what has the focus stands out")
	flags.IntVar(&r.scale, "scale", 0, "how large the menus are, in percent")
	flags.BoolVar(&r.chat, "chat", false, "show the chat")
	flags.StringVar(&r.device, "device", "", "what the hints name the buttons of: remote, keyboard or pad")
	flags.BoolVar(&r.windowed, "windowed", false, "show a normal window, without sound, for development")
	if err := flags.Parse(args); err != nil {
		return r, err
	}
	given := 0
	for _, m := range []order{{Kind: "channel", Value: *channel}, {Kind: "video", Value: *video}, {Kind: "clip", Value: *clip}} {
		if m.Value == "" {
			continue
		}
		if !m.valid() {
			return r, errors.New("--" + m.Kind + ": not what Twitch gives")
		}
		r.Kind, r.Value = m.Kind, m.Value
		given++
	}
	if given != 1 {
		return r, errors.New("expected one of --channel, --video or --clip")
	}
	if r.Do != "" && (r.Kind != "channel" || !slices.Contains([]string{"full", "close", "manage"}, r.Do)) {
		return r, errors.New("--do: expected full, close or manage, for a channel")
	}
	return r, nil
}

// part is where a stream shows, as fractions of the screen.
type part struct {
	ID     int     `json:"id"`
	Kind   string  `json:"kind"`
	Value  string  `json:"value"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Behind bool    `json:"behind"` // covered by the main stream, and playing
}

// fromTop sorts what shows by height: the main stream, the first one, is below the
// others, except those that it covers.
func fromTop(parts []part) []part {
	var above, behind []part
	for _, p := range parts {
		if p.Behind {
			behind = append(behind, p)
		} else {
			above = append(above, p)
		}
	}
	slices.Reverse(above)
	return append(above, behind...)
}

// over reports whether a stream is a small picture over the main one, rather than next
// to it, where the edges may touch.
func (p part) over(main part) bool {
	const touch = 0.002
	return p.ID != main.ID && !p.Behind &&
		p.X+touch < main.X+main.Width && main.X+touch < p.X+p.Width &&
		p.Y+touch < main.Y+main.Height && main.Y+touch < p.Y+p.Height
}

func validParts(parts []part) bool {
	seen := make(map[int]bool)
	for _, p := range parts {
		inside := p.X >= 0 && p.Y >= 0 && p.Width > 0 && p.Height > 0 && p.X+p.Width <= 1.001 && p.Y+p.Height <= 1.001
		if !inside || seen[p.ID] || !(order{Kind: p.Kind, Value: p.Value}).valid() {
			return false
		}
		seen[p.ID] = true
	}
	return len(parts) > 0 && len(parts) <= maxStreams
}

// Twitch only accepts to be embedded in a page from a named host, "localhost"
// here, so the pages come from a server that only this PC can reach.
type server struct {
	host     string // host and port, as the browser writes them
	token    string // proves that a request comes from our own pages
	files    http.Handler
	log      *slog.Logger
	orders   chan order
	keys     *hints.Keys
	words    http.Handler // what else it answers to our pages, on Linux only: see join
	policy   string       // of the pages
	settings string       // file of what the user chose in the player
	lives    string       // file in which the launcher tells who is live
	others   string       // and the one for the channels that are not followed
	playing  string       // file in which the launcher is told which channels are on the screen
	shown    []byte       // as last written there

	// What the pages may ask of the windows.
	close   func()
	focus   func()
	click   func(id int, x, y float64) // parts of the window
	confirm func(id int)               // that the content is for the user
	add     func() error               // lets the user choose one more channel, in the launcher
	told    func() error               // the launcher reads again which channels show
	leave   func() error               // goes to the list of channels there, while the stream goes on
	arrange func([]part)
}

// The page of a stream runs a script from Twitch, and the one above reads the chat
// and shows its pictures: nothing else may load.
const policy = "default-src 'none'; script-src 'self' https://player.twitch.tv; " +
	"style-src 'self' 'unsafe-inline'; font-src 'self'; connect-src 'self' wss://irc-ws.chat.twitch.tv; " +
	"img-src 'self' data: https://static-cdn.jtvnw.net; " +
	"frame-src https://player.twitch.tv https://clips.twitch.tv; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// listen starts the server.
func (s *server) listen() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		return err
	}
	s.host, s.token = "localhost:"+port, rand.Text()
	httpServer := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = httpServer.Serve(listener) }()
	return nil
}

// address returns the one of a page.
func (s *server) address(query url.Values) string {
	query.Set("token", s.token)
	return "http://" + s.host + "/player.html?" + query.Encode()
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Another site could point its own name at this server.
	if r.Host != s.host {
		http.Error(w, "unknown host", http.StatusForbidden)
		return
	}
	if s.words != nil && joins(r.URL.Path) {
		s.words.ServeHTTP(w, r)
		return
	}
	answer := map[string]http.HandlerFunc{
		"/close": s.onClose, "/focus": s.onFocus, "/click": s.onClick, "/confirm": s.onConfirm, "/add": s.onAsk(func() error { return s.add() }), "/leave": s.onAsk(func() error { return s.leave() }), "/arrange": s.onArrange,
		"/order": s.onOrder, "/state": s.onState, "/keys": s.keys.ServeHTTP, "/settings": s.onSettings,
	}[r.URL.Path]
	if answer != nil {
		if r.Method != http.MethodPost || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(s.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		answer(w, r)
		return
	}
	w.Header().Set("Content-Security-Policy", cmp.Or(s.policy, policy))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Twitch checks which site embeds it, but needs no more than its name: the
	// address holds the token.
	w.Header().Set("Referrer-Policy", "origin")
	s.files.ServeHTTP(w, r)
}

func (s *server) onClose(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
	s.close()
}

func (s *server) onFocus(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
	s.focus()
}

func (s *server) onClick(w http.ResponseWriter, r *http.Request) {
	id, errID := strconv.Atoi(r.URL.Query().Get("id"))
	x, errX := strconv.ParseFloat(r.URL.Query().Get("x"), 64)
	y, errY := strconv.ParseFloat(r.URL.Query().Get("y"), 64)
	if errors.Join(errID, errX, errY) != nil || math.IsNaN(x+y) || min(x, y) < 0 || max(x, y) > 1 {
		http.Error(w, "bad place", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	s.click(id, x, y)
}

func (s *server) onConfirm(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil {
		http.Error(w, "bad stream", http.StatusBadRequest)
		return
	}
	s.confirm(id) // before the answer: the page asks again after it
	w.WriteHeader(http.StatusNoContent)
}

// onAsk is for what the launcher does.
func (s *server) onAsk(ask func() error) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if err := ask(); err != nil {
			s.log.Warn("no launcher to choose a channel in", "error", err)
			http.Error(w, "no launcher", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) onArrange(w http.ResponseWriter, r *http.Request) {
	var parts []part
	if err := json.NewDecoder(r.Body).Decode(&parts); err != nil || !validParts(parts) {
		http.Error(w, "bad arrangement", http.StatusBadRequest)
		return
	}
	s.arrange(parts) // before the answer: the page sends one at a time
	s.tellPlaying(parts)
	w.WriteHeader(http.StatusNoContent)
}

// tellPlaying lets the launcher list the channels, the main one first, and ask about
// those that are not followed.
func (s *server) tellPlaying(parts []part) {
	logins := []string{}
	for _, p := range parts {
		if p.Kind == "channel" {
			logins = append(logins, p.Value)
		}
	}
	data, err := json.Marshal(logins)
	if err != nil || bytes.Equal(data, s.shown) {
		return
	}
	if err := atomicfile.Write(s.playing, data); err != nil {
		s.log.Warn("the launcher does not know what plays", "error", err)
		return
	}
	s.shown = data
	_ = s.told() // without a launcher, nobody needs to know
}

// onOrder answers once the launcher asks for something else to play, or with nothing
// after a while.
func (s *server) onOrder(w http.ResponseWriter, r *http.Request) {
	select {
	case o := <-s.orders:
		s.answer(w, o)
	case <-time.After(orderWait):
		w.WriteHeader(http.StatusNoContent)
	case <-r.Context().Done():
	}
}

// onState gives the files as they are: the page checks what they hold.
func (s *server) onState(w http.ResponseWriter, _ *http.Request) {
	s.answer(w, map[string]json.RawMessage{"settings": readJSON(s.settings), "lives": readJSON(s.lives), "others": readJSON(s.others)})
}

func readJSON(path string) json.RawMessage {
	data, err := os.ReadFile(path)
	if err != nil || !json.Valid(data) {
		return json.RawMessage("null")
	}
	return data
}

func (s *server) onSettings(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil || !json.Valid(data) {
		http.Error(w, "bad settings", http.StatusBadRequest)
		return
	}
	if err := atomicfile.Write(s.settings, data); err != nil {
		s.log.Warn("settings not saved", "error", err)
		http.Error(w, "not saved", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) answer(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(value); err != nil {
		s.log.Warn("no answer to the page", "error", err)
	}
}
