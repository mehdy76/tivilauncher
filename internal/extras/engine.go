package extras

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// EngineVersion is the release of mpv that reads the videos. Change it, the size and
// the hash together: the next video then replaces the one installed.
const EngineVersion = "0.42.0"

// Engine is mpv, in the official zip. It is under the GPL: downloaded when a video is
// first played, never shipped.
var Engine = Extra{
	Name: "mpv",
	url:  "https://github.com/mpv-player/mpv/releases/download/v" + EngineVersion + "/mpv-v" + EngineVersion + "-x86_64-pc-windows-msvc.zip",
	size: 28696222,
	hash: "8dd69cbab079086765fa5d873c09513b2834b85d146c1301718a757e8c0595ef",
}

const (
	versionFile = "VERSION"
	// largest is more than any file of the zip, which holds 66 MB.
	largest = 256 << 20
)

// engineFiles are all that is kept of the zip.
var engineFiles = []string{"mpv.exe", "vulkan-1.dll"}

// EngineInstalled reports whether dir holds the engine of this release.
func EngineInstalled(dir string) bool { return installed(dir, EngineVersion) }

func installed(dir, version string) bool {
	data, err := os.ReadFile(filepath.Join(dir, versionFile))
	if err != nil || strings.TrimSpace(string(data)) != version {
		return false
	}
	for _, name := range engineFiles {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

// InstallEngine downloads the engine and puts it in dir, for the current account.
// progress receives what is downloaded and the total, in bytes.
func InstallEngine(ctx context.Context, dir string, progress func(done, total int64)) error {
	return Engine.unpack(ctx, newHTTPClient(), dir, EngineVersion, progress)
}

// unpack downloads a zip and takes the engine out of it, into a new folder that then
// takes the place of dir: what was there stays until the new one is complete.
func (e Extra) unpack(ctx context.Context, client *http.Client, dir, version string, progress func(done, total int64)) (err error) {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, "download-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(work)) }()
	archive := filepath.Join(work, "engine.zip")
	if err := e.download(ctx, client, archive, progress); err != nil {
		return fmt.Errorf("download %s: %w", e.Name, err)
	}
	fresh := filepath.Join(work, "new")
	take := extract
	if e.whole {
		take = extractAll
	}
	if err := take(archive, fresh); err != nil {
		return fmt.Errorf("install %s: %w", e.Name, err)
	}
	if err := os.WriteFile(filepath.Join(fresh, versionFile), []byte(version+"\n"), 0o600); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return swap(dir, fresh, filepath.Join(work, "old"))
}

// extract takes the files of the engine out of the zip, under their own names: a zip
// with a name that leads elsewhere is refused whole.
func extract(archive, dir string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	files := make(map[string]*zip.File)
	for _, f := range reader.File {
		if !filepath.IsLocal(f.Name) || strings.Contains(f.Name, `\`) {
			return errors.New("unexpected name in the zip")
		}
		files[f.Name] = f
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	for _, name := range engineFiles {
		f := files[name]
		if f == nil || !f.Mode().IsRegular() || f.UncompressedSize64 > largest {
			return fmt.Errorf("the zip has no %s", name)
		}
		if err := copyOut(f, filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// extractAll takes every file out of the zip. A name that leads elsewhere refuses it whole.
func extractAll(archive, dir string) error {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	for _, f := range reader.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !filepath.IsLocal(f.Name) || strings.Contains(f.Name, `\`) || !f.Mode().IsRegular() || f.UncompressedSize64 > largest {
			return errors.New("unexpected file in the zip")
		}
		path := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := copyOut(f, path); err != nil {
			return err
		}
	}
	return nil
}

func copyOut(f *zip.File, path string) error {
	from, err := f.Open()
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	// The reader fails on a file longer than the zip says.
	_, err = io.Copy(to, io.LimitReader(from, largest))
	return errors.Join(err, to.Close())
}

// swap puts fresh at dir, and what was there at old. It fails while the old engine
// runs, and leaves it as it was.
func swap(dir, fresh, old string) error {
	err := os.Rename(dir, old)
	had := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(fresh, dir); err != nil {
		if had {
			err = errors.Join(err, os.Rename(old, dir))
		}
		return err
	}
	return nil
}
