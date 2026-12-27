package photos

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"tivilauncher/internal/module"
)

const (
	// keepListed pictures are known at least, once listed: more than two folders of
	// internal/files hold.
	keepListed = 45_000
	// A cover is looked for in this many entries of a folder, and of as many folders in it.
	coverEntries = 512
	coverFolders = 8
)

// cleaned writes the chosen folders the usual way. A share has no last separator.
func cleaned(folders []string) []string {
	list := make([]string, 0, len(folders))
	for _, folder := range folders {
		folder = filepath.Clean(folder)
		if strings.HasPrefix(folder, `\\`) {
			folder = strings.TrimRight(folder, `\`)
		}
		list = append(list, folder)
	}
	return list
}

// Folders are those chosen on the PC.
func (l *Library) Folders() []string { return slices.Clone(l.folders) }

// Picture makes a file of a folder known to Handler, unless the page cannot show it or
// it is a link.
func (l *Library) Picture(folder string, info fs.FileInfo) module.Picture {
	if typeOf(info.Name()) == "" {
		return module.Picture{}
	}
	_, regular, cloud := kind(info)
	if !regular {
		return module.Picture{}
	}
	p := &photo{file: file{root: folder, path: filepath.Join(folder, info.Name()), size: info.Size(), mod: info.ModTime(), cloud: cloud}}
	id := idOf(p.path, p.size, p.mod.UnixNano())
	l.mu.Lock()
	defer l.mu.Unlock()
	l.keep(id, p)
	picture := module.Picture{ID: id}
	if scanned := l.byID[id]; scanned != nil {
		picture.Taken = scanned.taken
	}
	return picture
}

// keep forgets the oldest half of what was listed, once there is too much of it.
func (l *Library) keep(id string, p *photo) {
	if len(l.listed[0]) >= keepListed {
		l.listed = [2]map[string]*photo{{}, l.listed[0]}
	}
	l.listed[0][id] = p
}

func (l *Library) find(id string) *photo {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, known := range []map[string]*photo{l.byID, l.listed[0], l.listed[1]} {
		if p := known[id]; p != nil {
			return p
		}
	}
	return nil
}

// Taken is when the camera took a picture, else the date of its file. One that is only
// in the cloud is not downloaded for that.
func (l *Library) Taken(path string) time.Time {
	info, err := os.Lstat(path)
	if err != nil {
		return time.Time{}
	}
	if _, regular, cloud := kind(info); regular && !cloud && typeOf(path) != "" {
		if m, ok := readFile(path); ok && !m.taken.IsZero() {
			return m.taken
		}
	}
	return info.ModTime()
}

// Cover is the id of a picture of a folder, or of a folder in it, or "". It follows no
// link, and downloads nothing.
func (l *Library) Cover(ctx context.Context, folder string) string {
	info, err := os.Lstat(folder)
	if err != nil {
		return ""
	}
	if dir, _, _ := kind(info); !dir {
		return ""
	}
	id, folders := l.first(folder)
	for _, name := range folders[:min(len(folders), coverFolders)] {
		if id != "" || ctx.Err() != nil {
			break
		}
		id, _ = l.first(filepath.Join(folder, name))
	}
	return id
}

// first is the first picture of a folder, or the folders in it.
func (l *Library) first(path string) (id string, folders []string) {
	folder, err := os.Open(path)
	if err != nil {
		return "", nil
	}
	defer folder.Close()
	entries, _ := folder.ReadDir(coverEntries) // what could be read is enough
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || hidden(info) {
			continue
		}
		dir, _, cloud := kind(info)
		if dir {
			folders = append(folders, info.Name())
		} else if !cloud {
			if picture := l.Picture(path, info); picture.ID != "" {
				return picture.ID, nil
			}
		}
	}
	return "", folders
}

func hidden(info fs.FileInfo) bool {
	if strings.HasPrefix(info.Name(), ".") || slices.Contains(ignored, strings.ToLower(info.Name())) {
		return true
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
}
