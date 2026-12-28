package update

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tivilauncher/internal/atomicfile"
)

const (
	checkTimeout    = 30 * time.Second
	downloadTimeout = 15 * time.Minute
)

var errNoRelease = errors.New("no release")

// client reads the releases of a public GitHub repository, without an account.
type client struct {
	Format
	base string // of the releases
	key  ed25519.PublicKey
	dir  string // where releases are downloaded
	http *http.Client
}

func newClient(dir string) *client {
	return &client{
		Format: native,
		base:   "https://github.com/" + Repository + "/releases",
		key:    publicKey(),
		dir:    dir,
		http: &http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if r.URL.Scheme != "https" || len(via) >= 5 {
				return errors.New("redirect refused")
			}
			return nil
		}},
	}
}

// latest describes the last release that is neither a draft nor a pre-release.
func (c *client) latest(ctx context.Context) (Manifest, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	data, err := c.get(ctx, "/latest/download/"+c.Manifest, maxManifest)
	if err != nil {
		return Manifest{}, nil, err
	}
	m, err := c.parse(data, c.key)
	return m, data, err
}

// fetch leaves the release in the directory, unless it is there already.
func (c *client) fetch(ctx context.Context, m Manifest, description []byte) error {
	path := filepath.Join(c.dir, c.Archive)
	archive, err := readFile(path, maxArchive)
	if err != nil || !m.matches(archive) {
		ctx, cancel := context.WithTimeout(ctx, downloadTimeout)
		defer cancel()
		// Not "latest", which may have changed since.
		if archive, err = c.get(ctx, "/download/v"+m.Version+"/"+c.published(m.Version), maxArchive); err != nil {
			return err
		}
		if !m.matches(archive) {
			return errors.New("the archive is not the one that was signed")
		}
		if err := atomicfile.Write(path, archive); err != nil {
			return err
		}
	}
	return atomicfile.Write(filepath.Join(c.dir, c.Manifest), description)
}

// clean removes a release that is not needed any more.
func (c *client) clean() {
	_ = os.Remove(filepath.Join(c.dir, c.Manifest))
	_ = os.Remove(filepath.Join(c.dir, c.Archive))
}

func (c *client) get(ctx context.Context, path string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "TiviLauncher")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		return readAll(response.Body, limit)
	case http.StatusNotFound:
		return nil, errNoRelease
	}
	return nil, fmt.Errorf("GitHub answered %s", response.Status)
}
