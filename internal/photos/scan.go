package photos

import (
	"cmp"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	maxDepth  = 12
	maxPhotos = 100_000
)

// extensions of the photos, with their types.
var extensions = map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}

// drawings are the other pictures that WebView2 shows. The screensaver leaves them out.
var drawings = map[string]string{".gif": "image/gif", ".bmp": "image/bmp", ".avif": "image/avif"}

func typeOf(name string) string {
	extension := strings.ToLower(filepath.Ext(name))
	return cmp.Or(extensions[extension], drawings[extension])
}

// Folders that hold copies or deleted pictures, on a PC or on a NAS.
var ignored = []string{"$recycle.bin", "system volume information", "@eadir", "#recycle", "@recycle"}

// file is a photo found in a folder.
type file struct {
	root string // the folder that was chosen, or listed
	path string
	size int64
	mod  time.Time
	// cloud: its content is not on this PC, and reading it would download it.
	cloud bool
}

// Attributes of the files that OneDrive and the like keep online.
const (
	attributeOffline = 0x1000
	attributeRecall  = 0x400000
)

// kind tells what an entry of a folder is, links never being followed: they could
// lead anywhere. A junction is one too, though Go does not call it a symlink.
func kind(info fs.FileInfo) (dir, regular, cloud bool) {
	mode := info.Mode()
	if mode&fs.ModeSymlink != 0 {
		return false, false, false
	}
	if mode.IsDir() {
		return true, false, false
	}
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		if data.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0 {
			return false, false, false // a junction
		}
		cloud = data.FileAttributes&(attributeOffline|attributeRecall) != 0
	}
	// Irregular files are those of the cloud, of deduplication and the like.
	return false, mode&(fs.ModeDevice|fs.ModeNamedPipe|fs.ModeSocket) == 0, cloud
}

// walk lists the photos of a folder and of those under it, and reports whether the
// folder itself could be read.
func walk(ctx context.Context, root string, found []file) (list []file, reached bool) {
	type pending struct {
		path  string
		depth int
	}
	list = found
	queue := []pending{{root, 0}}
	for len(queue) > 0 && len(list) < maxPhotos && ctx.Err() == nil {
		at := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(at.path)
		if err != nil && len(entries) == 0 {
			continue
		}
		reached = reached || at.depth == 0
		for _, entry := range entries {
			name := entry.Name()
			// On Windows the listing already tells the rest: no other request.
			info, err := entry.Info()
			if err != nil || strings.HasPrefix(name, ".") {
				continue
			}
			path := filepath.Join(at.path, name)
			dir, regular, cloud := kind(info)
			switch extension := strings.ToLower(filepath.Ext(name)); {
			case dir:
				if at.depth < maxDepth && !slices.Contains(ignored, strings.ToLower(name)) {
					queue = append(queue, pending{path, at.depth + 1})
				}
			case !regular:
			case extensions[extension] != "" && len(list) < maxPhotos:
				list = append(list, file{root: root, path: path, size: info.Size(), mod: info.ModTime(), cloud: cloud})
			}
		}
	}
	return list, reached
}

// within reports whether path is still a file under root with no link on the way:
// a folder may have been replaced by a junction since it was read.
func within(root, path string) bool {
	rest, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rest) {
		return false
	}
	at := root
	parts := strings.Split(rest, string(filepath.Separator))
	for i, part := range parts {
		at = filepath.Join(at, part)
		info, err := os.Lstat(at)
		if err != nil {
			return false
		}
		dir, regular, _ := kind(info)
		if last := i == len(parts)-1; last && !regular || !last && !dir {
			return false
		}
	}
	return true
}
