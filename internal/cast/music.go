package cast

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The files where UxPlay writes what it hears, next to its program: these names have no
// letter that it could misread, as the path of an account may.
const (
	textFile   = "music.txt"
	coverFile  = "music.img"
	remoteFile = "music.key"
)

const (
	musicPoll = 300 * time.Millisecond
	// silence is how long without progress means a pause: UxPlay tells it each second.
	silence = 2500 * time.Millisecond
	// assumed is how long an order is believed before what UxPlay says.
	assumed = 4 * time.Second
	// abandoned ends the music of a device that cannot be controlled: nothing else would.
	abandoned = 5 * time.Minute
	// jump is how far the position may be from what the page counts.
	jump = 3 * time.Second

	largestCover = 16 << 20
	// blankCover is more than the empty picture that UxPlay writes without a cover.
	blankCover = 100
)

// Music is what a device plays here without a picture. Mirrored in frontend/src/types.ts.
type Music struct {
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	// Cover is the address of the picture, which changes with it. Empty without one.
	Cover   string `json:"cover"`
	Playing bool   `json:"playing"`
	// Position is in milliseconds, at the time At, and goes on while Playing.
	Position int64 `json:"position"`
	At       int64 `json:"at"`
	Length   int64 `json:"length"` // zero when unknown, as for a radio
	// Remote is whether the device can be controlled.
	Remote bool `json:"remote"`
}

// Player follows the music that UxPlay receives. Its methods are safe for concurrent use.
type Player struct {
	dir     string
	changed func()
	send    func(ctx context.Context, key remoteKey, command string) error
	now     func() time.Time

	mu       sync.Mutex
	on       bool
	music    Music // Position and At are those last told
	picture  []byte
	key      remoteKey
	missing  int       // how many looks did not find the key
	beat     time.Time // the last progress, zero before any for this title
	position time.Duration
	last     time.Time // the last sign of life
	believed time.Time // until when Playing is what was asked
	text     watched
	cover    watched
}

// NewPlayer follows the program exe. changed is called without any lock held.
func NewPlayer(exe string, changed func()) *Player {
	r := &remote{}
	return &Player{dir: filepath.Dir(exe), changed: changed, send: r.send, now: time.Now}
}

// Music returns what plays, nil without anything.
func (p *Player) Music() *Music {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.on {
		return nil
	}
	m := p.music
	return &m
}

var (
	musicStarts = regexp.MustCompile(`^ct=(\d+) spf=`)
	progress    = regexp.MustCompile(`^audio progress \(min:sec\):\s*(\d+):(\d\d); remaining:.*; track length (\d+):(\d\d)`)
)

// Line reads what UxPlay says.
func (p *Player) Line(line string) {
	if found := progress.FindStringSubmatch(line); found != nil {
		p.progress(clock(found[1], found[2]), clock(found[3], found[4]))
		return
	}
	if found := musicStarts.FindStringSubmatch(line); found != nil {
		// The sound that comes with a picture has another format.
		if found[1] == "2" {
			p.start()
		} else {
			p.Stop()
		}
		return
	}
	if strings.HasPrefix(line, "Initialized server socket(s)") {
		p.Stop()
		_ = os.Remove(filepath.Join(p.dir, remoteFile)) // of a device that has gone
	}
}

func clock(minutes, seconds string) time.Duration {
	m, _ := strconv.Atoi(minutes)
	s, _ := strconv.Atoi(seconds)
	return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
}

func (p *Player) start() {
	p.mu.Lock()
	now := p.now()
	if !p.on {
		p.on = true
		p.music = Music{Playing: true, At: now.UnixMilli()}
		p.picture, p.key, p.missing = nil, remoteKey{}, 0
		p.beat, p.position, p.believed = time.Time{}, 0, time.Time{}
		p.text, p.cover = watched{}, watched{}
	}
	p.last = now
	p.mu.Unlock()
	p.changed()
}

// Stop forgets the music: the device or UxPlay has gone, or shows a picture.
func (p *Player) Stop() {
	p.mu.Lock()
	was := p.on
	p.on, p.picture = false, nil
	p.mu.Unlock()
	if was {
		p.changed()
	}
}

func (p *Player) progress(position, length time.Duration) {
	p.mu.Lock()
	if !p.on {
		p.mu.Unlock()
		return
	}
	now := p.now()
	p.beat, p.last, p.position = now, now, position
	changed := p.music.Length != length.Milliseconds()
	p.music.Length = length.Milliseconds()
	if !p.music.Playing && now.After(p.believed) {
		p.music.Playing, changed = true, true
	}
	told := time.Duration(p.music.Position) * time.Millisecond
	if p.music.Playing {
		told += now.Sub(time.UnixMilli(p.music.At))
	}
	if changed = changed || (position-told).Abs() > jump; changed {
		p.music.Position, p.music.At = position.Milliseconds(), now.UnixMilli()
	}
	p.mu.Unlock()
	if changed {
		p.changed()
	}
}

// Run looks at the files until ctx ends.
func (p *Player) Run(ctx context.Context) {
	ticker := time.NewTicker(musicPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			p.look()
		case <-ctx.Done():
			return
		}
	}
}

func (p *Player) look() {
	p.mu.Lock()
	if !p.on {
		p.mu.Unlock()
		return
	}
	now, before := p.now(), p.music
	if key, ok := readKey(filepath.Join(p.dir, remoteFile)); ok {
		p.key, p.missing, p.music.Remote = key, 0, true
	} else {
		p.missing++
	}
	// UxPlay removes the key when the device leaves. Once may be while it writes it.
	if p.music.Remote && p.missing > 1 || !p.music.Remote && now.Sub(p.last) > abandoned {
		p.mu.Unlock()
		p.Stop()
		return
	}
	if data, ok := p.text.read(filepath.Join(p.dir, textFile)); ok {
		p.titles(string(data))
	}
	if data, ok := p.cover.read(filepath.Join(p.dir, coverFile)); ok {
		p.picture, p.music.Cover = nil, ""
		if len(data) > blankCover && pictureType(data) != "" {
			sum := sha256.Sum256(data)
			p.picture, p.music.Cover = data, coverPrefix+hex.EncodeToString(sum[:8])
		}
	}
	// Without any progress, as for a radio, nothing tells that it is paused.
	if p.music.Playing && !p.beat.IsZero() && now.Sub(p.beat) > silence && now.After(p.believed) {
		p.music.Playing, p.music.Position, p.music.At = false, p.position.Milliseconds(), now.UnixMilli()
	}
	changed := p.music != before
	p.mu.Unlock()
	if changed {
		p.changed()
	}
}

// titles needs p.mu.
func (p *Player) titles(text string) {
	var title, artist, album string
	for line := range strings.Lines(strings.TrimRight(text, "\x00")) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), ": ")
		switch name {
		case "Title":
			title = value
		case "Artist":
			artist = value
		case "Album":
			album = value
		}
	}
	if title == p.music.Title && artist == p.music.Artist && album == p.music.Album {
		return
	}
	p.music.Title, p.music.Artist, p.music.Album = title, artist, album
	// The next one may not tell its progress.
	if now := p.now(); now.Sub(p.beat) > time.Second {
		p.beat, p.position = time.Time{}, 0
		p.music.Position, p.music.Length, p.music.At = 0, 0, now.UnixMilli()
	}
}

// What Press can ask.
const (
	PressPlay     = "play" // or pause
	PressNext     = "next"
	PressPrevious = "previous"
)

var commands = map[string]string{PressPlay: "playpause", PressNext: "nextitem", PressPrevious: "previtem"}

// Press asks something to the device.
func (p *Player) Press(ctx context.Context, button string) error {
	command, known := commands[button]
	if !known {
		return fmt.Errorf("unknown button %q", button)
	}
	p.mu.Lock()
	key, ready := p.key, p.on && p.music.Remote
	p.mu.Unlock()
	if !ready {
		return errNoRemote
	}
	if err := p.send(ctx, key, command); err != nil {
		return err
	}
	if button != PressPlay {
		return nil
	}
	p.mu.Lock()
	now := p.now()
	if p.music.Playing {
		p.music.Position += now.UnixMilli() - p.music.At
		if p.music.Length > 0 {
			p.music.Position = min(p.music.Position, p.music.Length)
		}
	}
	p.music.Playing, p.music.At = !p.music.Playing, now.UnixMilli()
	p.believed = now.Add(assumed)
	p.mu.Unlock()
	p.changed()
	return nil
}

const coverPrefix = "/airplay-cover/"

// Handler answers the cover, and passes the rest on to next.
func (p *Player) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, coverPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		p.mu.Lock()
		data, current := p.picture, p.music.Cover
		p.mu.Unlock()
		if data == nil || r.URL.Path != current {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", pictureType(data))
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
	})
}

// pictureType is empty for what a cover cannot be.
func pictureType(data []byte) string {
	if kind := http.DetectContentType(data); kind == "image/jpeg" || kind == "image/png" {
		return kind
	}
	return ""
}

// watched is a file that another program writes at any time.
type watched struct {
	size  int64
	mod   time.Time
	taken bool
}

// read gives the file once after each change, when it did not change since the last look:
// it may be only half written.
func (w *watched) read(path string) ([]byte, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	if info.Size() != w.size || !info.ModTime().Equal(w.mod) {
		*w = watched{size: info.Size(), mod: info.ModTime()}
		return nil, false
	}
	if w.taken || w.size > largestCover {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	w.taken = true
	return data, true
}
