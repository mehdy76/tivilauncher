package main

import (
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"tivilauncher/internal/twitch"
)

// media checks what the command line asks to play, exactly one thing, and returns
// it for the query of the page.
func media(channel, video, clip string) (url.Values, error) {
	page := url.Values{}
	for _, m := range []struct {
		name, value string
		valid       func(string) bool
	}{
		{"channel", channel, twitch.ValidLogin},
		{"video", video, twitch.ValidVideo},
		{"clip", clip, twitch.ValidClip},
	} {
		if m.value == "" {
			continue
		}
		if !m.valid(m.value) {
			return nil, errors.New("--" + m.name + ": not what Twitch gives")
		}
		page.Set(m.name, m.value)
	}
	if len(page) != 1 {
		return nil, errors.New("expected one of --channel, --video or --clip")
	}
	return page, nil
}

// Twitch only accepts to be embedded in a page from a named host, "localhost"
// here, so the page comes from a server that only this PC can reach.
type server struct {
	host  string // host and port, as the browser writes them
	token string // proves that a request comes from our own page
	close func()
	click func(x, y float64) // parts of the window
	files http.Handler
}

// The page runs a script from Twitch: nothing else may load.
const policy = "default-src 'none'; script-src 'self' https://player.twitch.tv; " +
	"style-src 'self' 'unsafe-inline'; font-src 'self'; connect-src 'self'; " +
	"frame-src https://player.twitch.tv https://www.twitch.tv https://clips.twitch.tv; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// serve starts the server and returns the address of the page.
func serve(dist fs.FS, page url.Values, closeWindow func(), click func(x, y float64)) (address string, err error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		return "", err
	}
	s := &server{host: "localhost:" + port, token: rand.Text(), close: closeWindow, click: click, files: http.FileServerFS(dist)}
	page.Set("token", s.token)
	httpServer := &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = httpServer.Serve(listener) }()
	return "http://" + s.host + "/player.html?" + page.Encode(), nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Another site could point its own name at this server.
	if r.Host != s.host {
		http.Error(w, "unknown host", http.StatusForbidden)
		return
	}
	if r.URL.Path == "/close" || r.URL.Path == "/click" {
		if r.Method != http.MethodPost || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Token")), []byte(s.token)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.URL.Path == "/click" {
			x, errX := strconv.ParseFloat(r.URL.Query().Get("x"), 64)
			y, errY := strconv.ParseFloat(r.URL.Query().Get("y"), 64)
			if errX != nil || errY != nil || !(x >= 0 && x <= 1 && y >= 0 && y <= 1) {
				http.Error(w, "bad place", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			s.click(x, y)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		s.close()
		return
	}
	w.Header().Set("Content-Security-Policy", policy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// Twitch checks which site embeds it, but needs no more than its name: the
	// address holds the token.
	w.Header().Set("Referrer-Policy", "origin")
	s.files.ServeHTTP(w, r)
}
