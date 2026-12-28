// Package extras installs the applications of other projects that the home screen
// opens: a given version of each, checked before it runs.
package extras

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	downloadTimeout = 3 * time.Hour // Ollama alone is 2 GB
	stallTimeout    = time.Minute   // without receiving anything
)

// Extra is the installer of an application.
type Extra struct {
	ID   string // of the application in the default settings, if it is one
	Name string
	url  string
	size int64
	hash string // SHA-256
	args []string
}

// ErrUnavailable means that this system has no such download: its packages
// bring the program, or nobody publishes one that could be checked.
var ErrUnavailable = errors.New("not available on this system")

// Available reports whether Install and Fetch have something to download.
func (e Extra) Available() bool { return e.url != "" }

// Install downloads the installer into a new directory of parent and runs it. To
// run it as administrator, parent must be closed to the other programs: one could
// swap the file after the check. progress, which may be nil, receives what is
// downloaded and the total, in bytes.
func (e Extra) Install(ctx context.Context, parent string, progress func(done, total int64)) (err error) {
	if !e.Available() {
		return fmt.Errorf("%s: %w", e.Name, ErrUnavailable)
	}
	dir, err := os.MkdirTemp(parent, "download-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	path := filepath.Join(dir, "installer.exe")
	if err := e.download(ctx, newHTTPClient(), path, progress); err != nil {
		return fmt.Errorf("download %s: %w", e.Name, err)
	}
	if err := run(ctx, path, e.args); err != nil {
		return fmt.Errorf("install %s: %w", e.Name, err)
	}
	return nil
}

func newHTTPClient() *http.Client {
	return &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) >= 5 {
			return errors.New("redirect refused")
		}
		return nil
	}}
}

func (e Extra) download(ctx context.Context, client *http.Client, path string, progress func(done, total int64)) error {
	ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	stalled := time.AfterFunc(stallTimeout, cancel)
	defer stalled.Stop()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, e.url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "TiviLauncher")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("the server answered %s", response.Status)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	sum := sha256.New()
	body := &watched{r: io.LimitReader(response.Body, e.size+1), received: func(done int64) {
		stalled.Reset(stallTimeout)
		if progress != nil {
			progress(done, e.size)
		}
	}}
	size, err := io.Copy(io.MultiWriter(file, sum), body)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if size != e.size || hex.EncodeToString(sum.Sum(nil)) != e.hash {
		return errors.New("not the expected file: it was not run")
	}
	return nil
}

// watched calls received whenever something arrives, with the size so far.
type watched struct {
	r        io.Reader
	done     int64
	received func(done int64)
}

func (w *watched) Read(p []byte) (int, error) {
	n, err := w.r.Read(p)
	if n > 0 {
		w.done += int64(n)
		w.received(w.done)
	}
	return n, err
}
