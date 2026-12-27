package video

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"regexp"

	"tivilauncher/internal/atomicfile"
)

// How the picture goes on the screen.
const (
	FitWhole = "whole"
	FitFill  = "fill" // cut rather than leave black bands
)

// NoSubtitles is the language of a user who turned them off.
const NoSubtitles = "off"

const (
	minSubtitleSize, maxSubtitleSize = 60, 200 // percent
	maxDelay                         = 30      // seconds
)

// Settings are what the user chose in the player. They are mirrored in
// frontend/src/video/types.ts.
type Settings struct {
	AudioLanguage    string `json:"audioLanguage"`    // of the last track chosen, "" for none yet
	SubtitleLanguage string `json:"subtitleLanguage"` // the same, or NoSubtitles
	SubtitleSize     int    `json:"subtitleSize"`
	// The delays are of the video that plays only: they are not saved.
	SubtitleDelay float64 `json:"subtitleDelay"`
	AudioDelay    float64 `json:"audioDelay"`
	Fit           string  `json:"fit"`
	Passthrough   bool    `json:"passthrough"` // the receiver decodes the sound
	AutoNext      bool    `json:"autoNext"`
}

// DefaultSettings are those of a player that was never used.
func DefaultSettings() Settings {
	return Settings{SubtitleSize: 100, Fit: FitWhole, AutoNext: true}
}

var language = regexp.MustCompile(`^[A-Za-z0-9-]{0,35}$`)

// Validate refuses what the player would not understand.
func (s Settings) Validate() error {
	switch {
	case !language.MatchString(s.AudioLanguage) || !language.MatchString(s.SubtitleLanguage):
		return errors.New("bad language")
	case s.SubtitleSize < minSubtitleSize || s.SubtitleSize > maxSubtitleSize:
		return errors.New("bad size")
	case !validDelay(s.SubtitleDelay) || !validDelay(s.AudioDelay):
		return errors.New("bad delay")
	case s.Fit != FitWhole && s.Fit != FitFill:
		return errors.New("bad fit")
	}
	return nil
}

func validDelay(seconds float64) bool { return math.Abs(seconds) <= maxDelay }

// ReadSettings returns the default ones when the file at path is of no use.
func ReadSettings(path string) Settings {
	s := DefaultSettings()
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &s) != nil || s.Validate() != nil {
		return DefaultSettings()
	}
	s.SubtitleDelay, s.AudioDelay = 0, 0
	return s
}

// Save writes them at path.
func (s Settings) Save(path string) error {
	s.SubtitleDelay, s.AudioDelay = 0, 0
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data)
}
