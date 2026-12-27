package photos

import (
	"bytes"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func info(t *testing.T, path string) fs.FileInfo {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestListedPictures(t *testing.T) {
	folder := t.TempDir()
	mod := time.Date(2020, 1, 1, 12, 0, 0, 0, time.Local)
	content := jpegWith(t, 40, 30, 1, "2024:07:14 18:30:05")
	for _, name := range []string{"a.jpg", "b.gif", "c.heic", "d.txt", "e.svg"} {
		write(t, filepath.Join(folder, name), content, mod)
	}
	l := New(slog.New(slog.DiscardHandler), t.TempDir(), nil, func() {}) // no folder is chosen
	if l.State().Status != StatusUnconfigured {
		t.Error(l.State())
	}
	h := l.Handler(http.NotFoundHandler())
	picture := l.Picture(folder, info(t, filepath.Join(folder, "a.jpg")))
	if w := get(h, "/photos/full/"+picture.ID); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), content) || !picture.Taken.IsZero() {
		t.Error(w.Code, picture)
	}
	gif := l.Picture(folder, info(t, filepath.Join(folder, "b.gif")))
	if w := get(h, "/photos/full/"+gif.ID); w.Code != 200 || w.Header().Get("Content-Type") != "image/gif" {
		t.Error(w.Code, w.Header())
	}
	for _, name := range []string{"c.heic", "d.txt", "e.svg"} {
		if p := l.Picture(folder, info(t, filepath.Join(folder, name))); p.ID != "" {
			t.Errorf("%s can be shown", name)
		}
	}
	if at := l.Taken(filepath.Join(folder, "a.jpg")); at.Year() != 2024 {
		t.Error(at)
	}
	if at := l.Taken(filepath.Join(folder, "c.heic")); !at.Equal(mod) {
		t.Error("not the date of the file:", at)
	}
	if at := l.Taken(filepath.Join(folder, "gone.jpg")); !at.IsZero() {
		t.Error(at)
	}

	// In a chosen folder, the date is known at once, and the ID is the same.
	l = scanned(t, folder)
	if p := l.Picture(folder, info(t, filepath.Join(folder, "a.jpg"))); p.ID != picture.ID || p.Taken.Year() != 2024 {
		t.Error(p)
	}
}

func TestListedPicturesAreForgotten(t *testing.T) {
	l := New(slog.New(slog.DiscardHandler), t.TempDir(), nil, func() {})
	for i := range 3 * keepListed {
		l.keep(strconv.Itoa(i), &photo{})
	}
	if n := len(l.listed[0]) + len(l.listed[1]); n > 2*keepListed {
		t.Error("kept", n)
	}
	if l.find(strconv.Itoa(2*keepListed)) == nil || l.find("0") != nil {
		t.Error("not the latest ones")
	}
}

func TestCovers(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	content := jpegWith(t, 40, 30, 0, "")
	for _, path := range []string{`own\a.txt`, `own\b.jpg`, `own\sub\0.jpg`, `below\notes.txt`, `below\2024\c.png`, `deep\1\2\d.jpg`, `nothing\.e.jpg`, `nothing\@eaDir\f.jpg`} {
		write(t, filepath.Join(root, path), content, now)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "link"), filepath.Join(root, "own")).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	l := New(slog.New(slog.DiscardHandler), t.TempDir(), nil, func() {})
	for folder, want := range map[string]string{"own": "b.jpg", "below": "c.png", "deep": "", "nothing": "", "link": "", "gone": ""} {
		got := ""
		if p := l.find(l.Cover(t.Context(), filepath.Join(root, folder))); p != nil {
			got = filepath.Base(p.path)
		}
		if got != want {
			t.Errorf("%s: %q, not %q", folder, got, want)
		}
	}
}

func TestChosenFoldersAreWrittenTheUsualWay(t *testing.T) {
	l := New(nil, t.TempDir(), []string{`D:/Photos/`, `\\nas\photos\`, `D:\`}, func() {})
	if got := l.Folders(); len(got) != 3 || got[0] != `D:\Photos` || got[1] != `\\nas\photos` || got[2] != `D:\` {
		t.Errorf("%q", got)
	}
}
