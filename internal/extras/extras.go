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
	// whole: every file of the zip is kept, where it is in it.
	whole bool
}

// VacuumTube shows YouTube. It installs for the current account, without
// administrator rights, and then updates itself.
var VacuumTube = Extra{
	ID: "youtube", Name: "VacuumTube",
	url:  "https://github.com/shy1132/VacuumTube/releases/download/v2.1.1/VacuumTube-Setup.exe",
	size: 241085193,
	hash: "bb9299b7712a2d1d32c02e1165e3a6776cfa2e80dfa05e098049892decac7b1d",
	args: []string{"/S", "/currentuser"},
}

// Jellyfin is Jellyfin Media Player, for all accounts: it needs administrator
// rights. Its successor, Jellyfin Desktop, only has pre-releases and installs
// elsewhere.
var Jellyfin = Extra{
	ID: "jellyfin", Name: "Jellyfin Media Player",
	url:  "https://github.com/jellyfin/jellyfin-desktop/releases/download/v1.12.0/JellyfinMediaPlayer-1.12.0-windows-x64.exe",
	size: 156347542,
	hash: "ad1e39a997bcaca481e54f026f04bca324aecf7a84d00da1e7c43d1eb5ee7014",
	args: []string{"/install", "/quiet", "/norestart"},
}

// Ollama runs the model of the assistant. It installs for the current account,
// starts, and then updates itself.
var Ollama = Extra{
	Name: "Ollama",
	url:  "https://github.com/ollama/ollama/releases/download/v0.40.26/OllamaSetup.exe",
	size: 2109369192,
	hash: "c9863bd8abebee1edc956b10513ee80e553e8a9e23c23b3b2ba342e9d4ffcd66",
	args: []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"},
}

// VoiceRuntime is what Microsoft gives to programs written in C++, among them
// whisper.cpp. It needs administrator rights.
var VoiceRuntime = Extra{
	Name: "Visual C++ runtime",
	url: "https://download.visualstudio.microsoft.com/download/pr/78d061c5-9ef3-42ab-98ed-3309d1095dc4/" +
		"9C02C9ED120F671B900E6B9471D890E3B2414117A7E53F4AE2E855466FA2B7C9/VC_redist.x64.exe",
	size: 18863624,
	hash: "9c02c9ed120f671b900e6b9471d890e3b2414117a7e53f4ae2e855466fa2b7c9",
	args: []string{"/install", "/quiet", "/norestart"},
}

// Install downloads the installer into a new directory of parent and runs it. To
// run it as administrator, parent must be closed to the other programs: one could
// swap the file after the check. progress, which may be nil, receives what is
// downloaded and the total, in bytes.
func (e Extra) Install(ctx context.Context, parent string, progress func(done, total int64)) (err error) {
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
