package phone

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"tivilauncher/brand"
)

//go:embed page
var page embed.FS

const (
	cookieName  = "phone"
	cookieLife  = 365 * 24 * time.Hour
	maxFailures = 10 // for a code of 6 digits
	maxBody     = 64 << 10
	lineDelay   = 150 * time.Millisecond
	maxPicture  = 8 << 20
	pictureTime = 15 * time.Second
	// pictureHosts are those of Twitch, YouTube and TMDB, as the services give them.
	pictureHosts = "https://static-cdn.jtvnw.net https://clips-media-assets.twitch.tv https://clips-media-assets2.twitch.tv https://*.ytimg.com https://yt3.ggpht.com https://yt3.googleusercontent.com https://image.tmdb.org"
)

// Keys is all that a phone can press.
// "ok-long" and "home-long" are buttons held, told once.
var Keys = []string{"up", "down", "left", "right", "ok", "ok-long", "back", "home", "home-long", "power", "volume-up", "volume-down", "mute", "erase"}

// handler serves the page at address, a host and a port.
func (s *Service) handler(address string) http.Handler {
	files, err := fs.Sub(page, "page")
	if err != nil {
		panic(err) // never: the name is a constant
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))
	mux.HandleFunc("GET /icon.png", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, brand.Icons, "icone/icone-512.png")
	})
	mux.HandleFunc("POST /pair", s.pair)
	for pattern, handle := range map[string]http.HandlerFunc{
		"POST /ping":         func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) },
		"POST /key/{name}":   s.key,
		"POST /text":         s.text,
		"POST /voice/start":  s.voiceStart,
		"POST /voice/sound":  s.voiceSound,
		"POST /voice/stop":   s.voiceStop,
		"GET /line":          s.line,
		"GET /mouse":         s.mouse,
		"GET /play":          s.play,
		"GET /manifest":      s.manifest,
		"GET /tv":            s.tv,
		"POST /do/{name}":    s.do,
		"GET /picture/{id}":  s.picture,
		"GET /file/{ticket}": s.give,
		"PUT /file":          s.take,
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !s.allowed(r) {
				http.Error(w, "not paired", http.StatusUnauthorized)
				return
			}
			handle(w, r)
		})
	}
	policy := "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data: " + pictureHosts + "; manifest-src 'self'; " +
		"connect-src 'self' wss://" + address + "; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	// No other site may send orders through the browser of a paired phone.
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Another site could point its own name at this server.
		if r.Host != address {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPut || r.URL.Path != "/file" { // which is as large as it says
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		}
		protected.ServeHTTP(w, r)
	})
}

// allowed tells whether a request comes from a paired phone.
func (s *Service) allowed(r *http.Request) bool {
	cookie, err := r.Cookie(cookieName)
	s.mu.Lock()
	defer s.mu.Unlock()
	return err == nil && s.enabled && same(cookie.Value, s.token)
}

// same is false for an empty secret, which is none.
func same(given, secret string) bool {
	return secret != "" && subtle.ConstantTimeCompare([]byte(given), []byte(secret)) == 1
}

// pair trades the code on the TV, or the token that an installed page holds, for
// a cookie. A code works once, and none does after too many wrong ones.
func (s *Service) pair(w http.ResponseWriter, r *http.Request) {
	given, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	known := same(string(given), s.token)
	added := !known && s.failures < maxFailures && same(string(given), s.code)
	switch {
	case added:
		s.code, s.paired = newCode(), true
	case !known:
		s.failures++
	}
	blocked, token := s.failures >= maxFailures, s.token
	s.mu.Unlock()
	switch {
	case known || added:
		http.SetCookie(w, &http.Cookie{
			Name: cookieName, Value: token, Path: "/", MaxAge: int(cookieLife.Seconds()),
			HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
		})
		w.WriteHeader(http.StatusNoContent)
	case blocked:
		http.Error(w, "too many wrong codes", http.StatusTooManyRequests)
	default:
		http.Error(w, "wrong code", http.StatusForbidden)
	}
	if added {
		s.log.Info("a phone was added")
		s.host.Changed()
	}
}

func (s *Service) key(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !slices.Contains(Keys, name) {
		http.Error(w, "unknown key", http.StatusNotFound)
		return
	}
	s.answer(w, s.host.Press(name))
}

// text writes on the TV.
func (s *Service) text(w http.ResponseWriter, r *http.Request) {
	var typed struct {
		Text string `json:"text"`
		Done bool   `json:"done"`
	}
	if err := json.NewDecoder(r.Body).Decode(&typed); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	s.answer(w, s.host.Write(typed.Text, typed.Done))
}

func (s *Service) answer(w http.ResponseWriter, err error) {
	if err != nil {
		s.log.Warn("an order of a phone was not carried out", "error", err)
		http.Error(w, "refused", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// tv tells what there is to see and to choose.
func (s *Service) tv(w http.ResponseWriter, r *http.Request) {
	reply(w, s.host.Show(r.URL.Query().Get("module")))
}

// do carries out an action, and gives its answer.
func (s *Service) do(w http.ResponseWriter, r *http.Request) {
	var argument json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&argument); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	answer, err := s.host.Do(r.Context(), r.PathValue("name"), argument)
	if err != nil {
		s.answer(w, err)
		return
	}
	reply(w, answer)
}

func reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

// picture passes on one that the phone could not load by itself.
func (s *Service) picture(w http.ResponseWriter, r *http.Request) {
	address := s.host.Picture(r.PathValue("id"))
	if address == "" {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), pictureTime)
	defer cancel()
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	response, err := http.DefaultClient.Do(ask)
	if err != nil {
		http.Error(w, "no picture", http.StatusBadGateway)
		return
	}
	defer func() { _ = response.Body.Close() }()
	kind := response.Header.Get("Content-Type")
	// A drawing may hold a script.
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(kind, "image/") || strings.HasPrefix(kind, "image/svg") {
		http.Error(w, "no picture", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = io.Copy(w, io.LimitReader(response.Body, maxPicture))
}

// line tells the phone what writing does, each time it changes.
func (s *Service) line(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	ctx := conn.CloseRead(context.Background()) // until the phone leaves
	ticker := time.NewTicker(lineDelay)
	defer ticker.Stop()
	var sent Line
	// The phone may be forgotten meanwhile.
	for s.allowed(r) {
		if line := s.host.Line(); line != sent {
			sent = line
			writing, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := wsjson.Write(writing, conn, line)
			cancel()
			if err != nil {
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) voiceStart(w http.ResponseWriter, _ *http.Request) {
	next := newMicrophone()
	s.mu.Lock()
	previous := s.speaking
	s.speaking = next
	s.mu.Unlock()
	if previous != nil {
		previous.end()
	}
	go s.host.Speak(next)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) microphone() *Microphone {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.speaking
}

func (s *Service) voiceSound(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if m := s.microphone(); m == nil || !m.add(data) {
		http.Error(w, "not listening", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// voiceStop answers once the sentence is transcribed.
func (s *Service) voiceStop(w http.ResponseWriter, r *http.Request) {
	m := s.microphone()
	if m == nil {
		http.Error(w, "not listening", http.StatusConflict)
		return
	}
	m.end()
	select {
	case <-m.done:
	case <-r.Context().Done():
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"text": m.text, "code": m.code})
}

// manifest describes the page once installed. An iPhone may give it a storage of
// its own, without the cookie of Safari: its address holds the token, after a #
// that no request sends.
func (s *Service) manifest(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	token := s.token
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/manifest+json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"name": "TiviLauncher", "short_name": "TiviLauncher",
		"id": "/", "scope": "/", "start_url": "/#" + token,
		"display": "standalone", "background_color": "#08060b", "theme_color": "#08060b",
		"icons": []map[string]string{{"src": "/icon.png", "sizes": "512x512", "type": "image/png"}},
	})
}
