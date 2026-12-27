package main

import (
	"path/filepath"

	"tivilauncher/internal/photos"
)

const photosDir = "photos" // the small pictures and what was read, in the data folder

// newPhotos reads the folders of the settings, which the window of the PC
// changes: the launcher then starts again.
func (l *Launcher) newPhotos(data string) {
	l.photos = photos.New(l.log.With("source", "photos"), filepath.Join(data, photosDir), l.cfg.Photos.Folders, l.publish)
}
