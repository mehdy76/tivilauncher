package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	_ "embed"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

// The pages speak to each other with a BroadcastChannel, which does not leave a browser:
// here the program carries their words from WebKitGTK to Chromium and back.

//go:embed words_linux.js
var wordsScript []byte

const (
	pathWords  = "/words"
	pathScript = "/words.js"
	pathPlayer = "/player.html"

	// wordsKept is how many words a page may be late by.
	wordsKept = 256
	tokenTime = 10 * time.Second
	wordTime  = 5 * time.Second
)

func joins(path string) bool {
	return path == pathWords || path == pathScript || path == pathPlayer
}

// join puts the script that carries the words in the pages.
func (s *server) join() {
	s.policy = strings.Replace(policy, "connect-src 'self'", "connect-src 'self' ws://"+s.host, 1)
	s.words = &words{server: s, pages: make(map[chan []byte]bool)}
}

type words struct {
	server *server

	mu    sync.Mutex
	pages map[chan []byte]bool
}

func (h *words) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case pathWords:
		h.carry(w, r)
	case pathScript:
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(wordsScript)
	default:
		page := httptest.NewRecorder()
		h.server.files.ServeHTTP(page, r)
		for name, values := range page.Header() {
			if name != "Content-Length" {
				w.Header()[name] = values
			}
		}
		w.Header().Set("Content-Security-Policy", h.server.policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "origin") // see server.go
		w.WriteHeader(page.Code)
		// Before the scripts of the page, which are modules: they wait for it.
		_, _ = w.Write(bytes.Replace(page.Body.Bytes(), []byte("<head>"), []byte(`<head><script src="`+pathScript+`"></script>`), 1))
	}
}

// carry gives what a page says to the others, until it goes.
func (h *words) carry(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil) // which refuses the pages of other sites
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(maxBody)
	first, cancel := context.WithTimeout(r.Context(), tokenTime)
	_, token, err := conn.Read(first)
	cancel()
	if err != nil || subtle.ConstantTimeCompare(token, []byte(h.server.token)) != 1 {
		_ = conn.Close(websocket.StatusPolicyViolation, "forbidden")
		return
	}
	heard := make(chan []byte, wordsKept)
	h.mu.Lock()
	h.pages[heard] = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.pages, heard)
		h.mu.Unlock()
	}()
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	go func() {
		defer stop()
		for {
			select {
			case word := <-heard:
				late, cancel := context.WithTimeout(ctx, wordTime)
				err := conn.Write(late, websocket.MessageText, word)
				cancel()
				if err != nil {
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		kind, word, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if kind == websocket.MessageText {
			h.tell(heard, word)
		}
	}
}

func (h *words) tell(from chan []byte, word []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for page := range h.pages {
		if page == from {
			continue
		}
		select {
		case page <- word:
		default: // a page that hangs
		}
	}
}
