package phone

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"tivilauncher/internal/module"
)

var errForgotten = errors.New("this phone is not paired any more")

// whilePaired stops a file on its way as soon as the phones are disconnected.
type whilePaired struct {
	io.ReadSeeker
	allowed func() bool
}

func (w whilePaired) Read(p []byte) (int, error) {
	if !w.allowed() {
		return 0, errForgotten
	}
	return w.ReadSeeker.Read(p)
}

// give sends a file, or the part of it that the phone still misses. It is never shown as
// a page: what it holds could then act as this one.
func (s *Service) give(w http.ResponseWriter, r *http.Request) {
	file, err := s.host.Give(r.Context(), r.PathValue("ticket"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(filepath.Base(file.Name())))
	http.ServeContent(w, r, "", info.ModTime(), whilePaired{file, func() bool { return s.allowed(r) }})
}

// take keeps a file that a phone sends. Its name and its folder are not in the address.
func (s *Service) take(w http.ResponseWriter, r *http.Request) {
	folder, wrong := url.PathUnescape(r.Header.Get("X-Folder"))
	name, bad := url.PathUnescape(r.Header.Get("X-Name"))
	if wrong != nil || bad != nil || r.ContentLength < 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	sent := module.Sent{Folder: folder, Name: name, Size: r.ContentLength, Body: body{r.Body, func() bool { return s.allowed(r) }}}
	if at, err := strconv.ParseInt(r.Header.Get("X-Modified"), 10, 64); err == nil && at > 0 {
		sent.Modified = time.UnixMilli(at)
	}
	answer, err := s.host.Take(r.Context(), sent)
	if err != nil {
		s.answer(w, err)
		return
	}
	reply(w, answer)
}

type body struct {
	io.Reader
	allowed func() bool
}

func (b body) Read(p []byte) (int, error) {
	if !b.allowed() {
		return 0, errForgotten
	}
	return b.Reader.Read(p)
}
