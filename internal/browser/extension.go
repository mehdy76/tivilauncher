package browser

import (
	"os"
	"path/filepath"
)

// CookieExtension returns the folder of the extension that answers the banners about
// cookies, or "" without one. It is only looked for beside the programs, where neither a
// page nor, once installed, the account of the user can write: an extension reads
// everything that pages show.
func CookieExtension(programs string) string {
	for _, folder := range []string{filepath.Join(programs, "extensions"), filepath.Join(programs, "extensions", "cookies")} {
		if info, err := os.Lstat(folder); err != nil || !info.IsDir() { // nor a link to elsewhere
			return ""
		}
	}
	folder := filepath.Join(programs, "extensions", "cookies")
	if info, err := os.Lstat(filepath.Join(folder, "manifest.json")); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return folder
}
