package photos

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Prefix of the addresses of the pictures, which the page knows too.
const Prefix = "/photos/"

// Handler answers the pictures, and passes the rest on to next. The page only
// names a photo found in the chosen folders, never a path:
// /photos/small/<id> or /photos/full/<id>.
func (l *Library) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, Prefix)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		size, id, _ := strings.Cut(rest, "/")
		l.mu.Lock()
		p := l.byID[id]
		l.mu.Unlock()
		if p == nil || (size != "small" && size != "full") || r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		// An id changes with its file, so the page may keep what it got.
		w.Header().Set("Cache-Control", "private, max-age=86400")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if size == "small" && l.small(w, r, id, p) {
			return
		}
		l.full(w, r, p)
	})
}

func (l *Library) full(w http.ResponseWriter, r *http.Request, p *photo) {
	if !within(filepath.Clean(p.root), p.path) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(p.path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", extensions[strings.ToLower(filepath.Ext(p.path))])
	http.ServeContent(w, r, "", p.mod, f)
}

// small serves the small picture, and reports whether there is one. There is none
// of a WebP, which Go does not decode, or of a broken or huge file: the page then
// gets the original, and shrinks it itself.
func (l *Library) small(w http.ResponseWriter, r *http.Request, id string, p *photo) bool {
	data, ok := l.cache.load(id)
	if !ok {
		if strings.EqualFold(filepath.Ext(p.path), ".webp") {
			return false
		}
		data, ok = l.make(id, p)
	}
	if !ok {
		return false
	}
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	return true
}

func (l *Library) make(id string, p *photo) ([]byte, bool) {
	l.gate.enter()
	defer l.gate.leave()
	if data, ok := l.cache.load(id); ok {
		return data, true // made while waiting
	}
	if !within(filepath.Clean(p.root), p.path) {
		return nil, false
	}
	f, err := os.Open(p.path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	orientation := readMeta(f).orientation
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, false
	}
	data, err := shrink(f, orientation)
	if err != nil {
		l.log.Debug("no small picture", "error", err)
		return nil, false
	}
	if err := l.cache.keep(id, data); err != nil {
		l.log.Warn("a small picture is not kept", "error", err)
	}
	return data, true
}
