// Package cookies holds the extension of Chromium that answers the banners about
// cookies, and puts it beside the programs. It refuses the cookies where it can.
//
// autoconsent.zip has the files of dist/addon-mv3 of @duckduckgo/autoconsent 19.6.0,
// as published on npm, and its licence, the Mozilla Public License 2.0. The source is on
// https://github.com/duckduckgo/autoconsent. The archive of npm has the integrity
// sha512-ekdHBORxcy5V8/9V0LklIjlESlMNgDzowkuEvBaMuINwJ+MpjMgdMUiu/8PJVKv8VaB41O7TskCP2169qAbxZQ==
package cookies

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed autoconsent.zip
var archive []byte

// manifest makes a folder an extension.
const manifest = "manifest.json"

// folder is where internal/browser looks for it.
func folder(programs string) string { return filepath.Join(programs, "extensions", "cookies") }

// Put writes the extension beside the programs, unless it is there already.
func Put(programs string) error {
	files, err := unpack()
	if err != nil {
		return err
	}
	dir := folder(programs)
	if same(dir, files) {
		return nil
	}
	if err := Remove(programs); err != nil {
		return err
	}
	for name, data := range files {
		if name != manifest {
			if err := write(filepath.Join(dir, name), data); err != nil {
				return err
			}
		}
	}
	// Last: without it, an interrupted copy is not taken for an extension.
	return write(filepath.Join(dir, manifest), files[manifest])
}

// Remove deletes it, and the folder of the extensions if nothing else is there.
func Remove(programs string) error {
	dir := folder(programs)
	if err := os.Remove(filepath.Join(dir, manifest)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	_ = os.Remove(filepath.Dir(dir)) // fails when it is not empty
	return nil
}

func unpack() (map[string][]byte, error) {
	r, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte)
	for _, f := range r.File {
		if !filepath.IsLocal(f.Name) {
			return nil, errors.New("cookies: unexpected name " + f.Name)
		}
		file, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(file)
		if err := errors.Join(err, file.Close()); err != nil {
			return nil, err
		}
		files[f.Name] = data
	}
	return files, nil
}

func same(dir string, files map[string][]byte) bool {
	for name, want := range files {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(got, want) {
			return false
		}
	}
	return true
}

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
