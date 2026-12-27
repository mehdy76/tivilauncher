package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"tivilauncher/internal/hints"
	"tivilauncher/internal/video"
)

const (
	maxBody = 1 << 14
	// viewWait is how long the page waits for news before asking again.
	viewWait = 25 * time.Second
)

// request is a whole command line. Only the order counts when the player runs already.
type request struct {
	video.Order
	language, theme, highlight string
	scale                      int
	device                     string
	windowed                   bool
	data                       string
}

func parse(args []string) (request, error) {
	var r request
	flags := flag.NewFlagSet("tivilauncher-video", flag.ContinueOnError)
	r.Flags(flags)
	flags.StringVar(&r.language, "language", "fr", "language of the messages")
	flags.StringVar(&r.theme, "theme", "velvet", "theme of the messages")
	flags.StringVar(&r.highlight, "highlight", "", "how much what has the focus stands out")
	flags.IntVar(&r.scale, "scale", 0, "how large the menus are, in percent")
	flags.StringVar(&r.device, "device", "", "what the hints name the buttons of: remote, keyboard or pad")
	flags.BoolVar(&r.windowed, "windowed", false, "show a normal window, without sound, for development")
	flags.StringVar(&r.data, "data", "", "folder of mpv and of what is remembered, for development")
	if err := flags.Parse(args); err != nil {
		return r, err
	}
	if flags.NArg() > 0 {
		return r, errors.New("too many words")
	}
	if r.data != "" && !filepath.IsAbs(r.data) {
		return r, errors.New("--data: expected a whole path")
	}
	return r, r.Validate()
}

// server gives the page to our own windows, and does what it asks. Only this PC can
// reach it.
type server struct {
	host   string // host and port, as the browser writes them
	token  string // proves that a request comes from our own pages
	files  http.Handler
	log    *slog.Logger
	player *player
	keys   *hints.Keys

	// What the page may ask of the windows, and of the launcher.
	close func()
	focus func()
	leave func() error
}

// The page needs nothing but what comes with it.
const policy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; " +
	"connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// listen starts the server.
func (s *server) listen() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	s.host, s.token = listener.Addr().String(), rand.Text()
	httpServer := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = httpServer.Serve(listener) }()
	return nil
}

// address returns the one of a page.
func (s *server) address(query url.Values) string {
	query.Set("token", s.token)
	return "http://" + s.host + "/video.html?" + query.Encode()
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Another site could point its own name at this server.
	if r.Host != s.host {
		http.Error(w, "unknown host", http.StatusForbidden)
		return
	}
	answer := map[string]http.HandlerFunc{
		"/state": s.onState, "/next": s.onNext, "/do": s.onDo, "/settings": s.onSettings, "/menus": s.onMenus,
		"/leave": s.onLeave, "/keys": s.keys.ServeHTTP, "/close": s.onWindow(func() { s.close() }), "/focus": s.onWindow(func() { s.focus() }),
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
	w.Header().Set("Content-Security-Policy", policy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer") // the address holds the token
	s.files.ServeHTTP(w, r)
}

func (s *server) onWindow(ask func()) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		ask()
	}
}

func (s *server) onState(w http.ResponseWriter, _ *http.Request) {
	view, settings := s.player.state()
	s.answer(w, map[string]any{"view": view, "settings": settings})
}

// onNext answers once something changed, or with nothing after a while.
func (s *server) onNext(w http.ResponseWriter, r *http.Request) {
	after, err := strconv.Atoi(r.URL.Query().Get("after"))
	if err != nil {
		http.Error(w, "bad number", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), viewWait)
	defer cancel()
	if view, ok := s.player.after(ctx, after); ok {
		s.answer(w, view)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// onDo does not open files: what the page shows is chosen in the launcher.
func (s *server) onDo(w http.ResponseWriter, r *http.Request) {
	var order video.Order
	if err := json.NewDecoder(r.Body).Decode(&order); err != nil || order.Do == video.Open || order.Validate() != nil {
		http.Error(w, "bad order", http.StatusBadRequest)
		return
	}
	s.player.post(func() { s.player.do(order) })
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) onSettings(w http.ResponseWriter, r *http.Request) {
	var settings video.Settings
	if err := json.NewDecoder(r.Body).Decode(&settings); err != nil || settings.Validate() != nil {
		http.Error(w, "bad settings", http.StatusBadRequest)
		return
	}
	s.player.post(func() { s.player.choice(settings) })
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) onMenus(w http.ResponseWriter, r *http.Request) {
	var menus struct {
		Bottom float64 `json:"bottom"`
		Left   bool    `json:"left"`
	}
	if err := json.NewDecoder(r.Body).Decode(&menus); err != nil || math.IsNaN(menus.Bottom) || menus.Bottom < 0 || menus.Bottom > 1 {
		http.Error(w, "bad height", http.StatusBadRequest)
		return
	}
	s.player.post(func() { s.player.cover(menus.Bottom, menus.Left) })
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) onLeave(w http.ResponseWriter, _ *http.Request) {
	if err := s.leave(); err != nil {
		s.log.Warn("no launcher to go back to", "error", err)
		http.Error(w, "no launcher", http.StatusServiceUnavailable)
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
