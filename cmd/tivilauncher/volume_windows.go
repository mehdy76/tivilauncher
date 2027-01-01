package main

import (
	"context"

	"tivilauncher/internal/volume"
	"tivilauncher/internal/volumebar"
)

// VolumeLook is told by the page, which alone knows the colours of the theme that shows.
func (l *Launcher) VolumeLook(look volumebar.Look) { l.volumeBar.SetLook(look) }

// showVolume draws the volume over anything each time the user changes it, until ctx ends.
func (l *Launcher) showVolume(ctx context.Context) error {
	go l.volumeBar.Run(ctx, func(err error) { l.log.Warn("cannot draw the volume", "error", err) })
	return volume.OnChange(ctx, func() {
		level, muted, err := volume.Read()
		if err != nil {
			l.log.Warn("read the volume", "error", err)
			return
		}
		l.volumeBar.Show(level, muted)
	})
}
