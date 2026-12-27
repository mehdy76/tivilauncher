// Package video is what the launcher and the player of the files of the PC,
// tivilauncher-video, say to each other. The launcher starts the player again to give an
// order, as for Twitch; the player says in PlayingFile what it plays.
package video

import (
	"encoding/json"
	"errors"
	"flag"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// PlayingFile, in the folder of the data, tells what plays. It changes with what the
	// player does, not with time: Position goes on from At.
	PlayingFile = "video-playing.json"
	// ResumeFile, there too, remembers where the user stopped.
	ResumeFile = "video-resume.json"
	// SettingsFile, there too, is what the user chose in the player.
	SettingsFile = "video-player.json"
)

// Do is an order to a player that runs. The empty one opens Path.
type Do string

// The orders are a closed set.
const (
	Open     Do = ""
	Toggle   Do = "toggle" // plays, or pauses
	Play     Do = "play"
	Pause    Do = "pause"
	Seek     Do = "seek"     // to Value, in seconds from the start
	Skip     Do = "skip"     // by Value seconds, which may be negative
	Next     Do = "next"     // video of the folder
	Previous Do = "previous" // the same
	Audio    Do = "audio"    // the track whose ID is Value
	Subtitle Do = "subtitle" // the same, 0 for none
	Speed    Do = "speed"    // Value is one of Speeds
)

// Speeds are those to choose from.
var Speeds = []float64{0.5, 0.75, 1, 1.25, 1.5, 2}

var orders = []Do{Open, Toggle, Play, Pause, Seek, Skip, Next, Previous, Audio, Subtitle, Speed}

// maxSeconds is longer than any video.
const maxSeconds = 1e6

// Order is one command line.
type Order struct {
	Do    Do      `json:"do"`
	Path  string  `json:"path,omitempty"` // to open
	Value float64 `json:"value,omitempty"`
	// Restart opens Path from its start, whatever is remembered.
	Restart bool `json:"restart,omitempty"`
}

// Validate refuses what the player would not understand. Whether the file exists is for
// the player to find out.
func (o Order) Validate() error {
	switch {
	case !slices.Contains(orders, o.Do):
		return errors.New("unknown order")
	case math.IsNaN(o.Value) || math.Abs(o.Value) > maxSeconds:
		return errors.New("bad value")
	case o.Do == Open:
		return validPath(o.Path)
	case o.Do == Seek && o.Value < 0:
		return errors.New("before the start")
	case (o.Do == Audio || o.Do == Subtitle) && (o.Value < 0 || o.Value != math.Trunc(o.Value)):
		return errors.New("bad track")
	case o.Do == Speed && !slices.Contains(Speeds, o.Value):
		return errors.New("bad speed")
	}
	return nil
}

// validPath wants a whole path to a file: neither an address, which mpv would open, nor
// a device.
func validPath(path string) error {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00\r\n") ||
		strings.HasPrefix(path, `\\.\`) || strings.HasPrefix(path, `\\?\`) || strings.Contains(path, "://") {
		return errors.New("expected the whole path of a file")
	}
	return nil
}

// Args are the command line of the order, which Flags reads.
func (o Order) Args() []string {
	var args []string
	if o.Do != Open {
		args = append(args, "--do="+string(o.Do))
	}
	if o.Path != "" {
		args = append(args, "--path="+o.Path)
	}
	if o.Value != 0 {
		args = append(args, "--value="+strconv.FormatFloat(o.Value, 'f', -1, 64))
	}
	if o.Restart {
		args = append(args, "--restart")
	}
	return args
}

// Flags adds the order to a command line. It must be validated once parsed.
func (o *Order) Flags(flags *flag.FlagSet) {
	flags.StringVar((*string)(&o.Do), "do", "", "what to do with the video that plays, rather than open one")
	flags.StringVar(&o.Path, "path", "", "file to play")
	flags.Float64Var(&o.Value, "value", 0, "seconds, track or speed, for --do")
	flags.BoolVar(&o.Restart, "restart", false, "play the file from its start")
}

// Track is a sound or subtitles to choose from.
type Track struct {
	ID int `json:"id"` // of mpv, from 1
	// Language is what the file says, such as "fre" or "fr-CA", or empty.
	Language string `json:"language,omitempty"`
	Title    string `json:"title,omitempty"`
	Codec    string `json:"codec,omitempty"`    // of mpv, such as "eac3" or "hdmv_pgs_subtitle"
	Channels int    `json:"channels,omitempty"` // of a sound
	Default  bool   `json:"default,omitempty"`
	Forced   bool   `json:"forced,omitempty"`   // only what is in a foreign language
	External bool   `json:"external,omitempty"` // a file next to the video
}

// Playing is what the player shows. It is mirrored in frontend/src/video/types.ts and
// told to the phones.
type Playing struct {
	// Path stays between the launcher and the player: PhonePlaying leaves it out.
	Path     string    `json:"path"`
	Title    string    `json:"title"`    // readable, see Title
	Position float64   `json:"position"` // in seconds, at At
	At       time.Time `json:"at"`
	Duration float64   `json:"duration"` // 0 while unknown
	Paused   bool      `json:"paused"`
	// Loading: nothing shows yet, or the disk is slow. Position does not go on.
	Loading   bool    `json:"loading"`
	Speed     float64 `json:"speed"`
	Audio     int     `json:"audio"`    // ID of the track, 0 for none
	Subtitle  int     `json:"subtitle"` // the same
	Audios    []Track `json:"audios"`   // never null
	Subtitles []Track `json:"subtitles"`
	Previous  bool    `json:"previous"` // the folder has a video before
	Next      bool    `json:"next"`
	NextTitle string  `json:"nextTitle,omitempty"`
}

// Now returns the position at a time.
func (p Playing) Now(now time.Time) float64 {
	position := p.Position
	if !p.Paused && !p.Loading {
		position += max(0, now.Sub(p.At).Seconds()) * p.Speed
	}
	if p.Duration > 0 {
		position = min(position, p.Duration)
	}
	return max(0, position)
}

// ReadPlaying returns what the player says in dir, or false when it says nothing.
func ReadPlaying(dir string) (Playing, bool) {
	var p Playing
	data, err := os.ReadFile(filepath.Join(dir, PlayingFile))
	if err != nil || json.Unmarshal(data, &p) != nil || p.Path == "" {
		return Playing{}, false
	}
	return p, true
}
