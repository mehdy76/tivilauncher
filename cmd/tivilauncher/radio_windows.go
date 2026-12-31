package main

import (
	"errors"
	"path/filepath"

	"tivilauncher/internal/radio"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/voice"
)

const radioFile = "radio.json" // the favourites and the last station, in the data folder

func (l *Launcher) newRadio(data string) {
	custom := make([]radio.Custom, len(l.cfg.Radio.Stations))
	for i, s := range l.cfg.Radio.Stations {
		custom[i] = radio.Custom(s)
	}
	var err error
	if l.radio, err = radio.New(filepath.Join(data, radioFile), custom); err != nil {
		l.log.Warn("the favourite stations are forgotten", "error", err)
	}
}

// PlayRadio makes a station heard, "" being the last one. The page plays it, and
// whatever played before is paused.
func (l *Launcher) PlayRadio(id string) error {
	l.hush()
	if l.layer() != stage.Page {
		l.closePanel()
	}
	l.arrange((*stage.Stage).Leave)
	l.mu.Lock()
	corner := l.multi.stage.Corner()
	if corner != "" {
		l.multi.silenced = corner
	}
	l.mu.Unlock()
	if corner != "" {
		go l.pauseApp(corner) // it plays beside the page
	}
	if music := l.cast.music.Music(); music != nil {
		go l.controlHeard(*music, "pause")
	}
	if err := l.radio.Play(id); errors.Is(err, radio.ErrUnknown) {
		return err
	} else if err != nil {
		l.log.Warn("the station will not be remembered", "error", err)
	}
	l.publish()
	return nil
}

// StopRadio does nothing when no station plays.
func (l *Launcher) StopRadio() {
	if l.radio.Stop() {
		l.publish()
	}
}

// SetRadioFavourite puts a station first, or back.
func (l *Launcher) SetRadioFavourite(id string, favourite bool) error {
	if err := l.radio.SetFavourite(id, favourite); err != nil {
		return err
	}
	l.publish()
	return nil
}

// stationNames are what can be asked for aloud.
func (l *Launcher) stationNames() (names []voice.App) {
	for _, s := range l.radio.State().Stations {
		names = append(names, voice.App{ID: s.ID, Name: s.Name})
	}
	return names
}
