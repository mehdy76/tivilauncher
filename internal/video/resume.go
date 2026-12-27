package video

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"

	"tivilauncher/internal/atomicfile"
)

const (
	// maxPlaces is how many files are remembered.
	maxPlaces = 300
	// resumeFrom: before, the video may as well start again.
	resumeFrom = 60
	// seenShare of a video, and the credits may be all that is left.
	seenShare = 0.95
)

// place is where the user stopped. The file is not named: this is no list of what was
// watched.
type place struct {
	File     string    `json:"file"`
	Position float64   `json:"position"`
	At       time.Time `json:"at"`
}

// Places remembers where the user stopped in each video, the last one first.
type Places struct {
	path string
	list []place
}

// OpenPlaces reads the file at path. Without one that can be read, nothing is remembered yet.
func OpenPlaces(path string) *Places {
	p := &Places{path: path}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &p.list) != nil {
		p.list = nil
	}
	return p
}

func fileKey(path string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(path)))
	return hex.EncodeToString(sum[:])
}

// Of returns where to start a video, in seconds.
func (p *Places) Of(path string) float64 {
	key := fileKey(path)
	if i := slices.IndexFunc(p.list, func(one place) bool { return one.File == key }); i >= 0 {
		return max(0, p.list[i].Position)
	}
	return 0
}

// Keep remembers where a video is, or forgets it when it has just started or is over.
func (p *Places) Keep(path string, position, duration float64, now time.Time) error {
	key := fileKey(path)
	before := len(p.list)
	list := slices.DeleteFunc(slices.Clone(p.list), func(one place) bool { return one.File == key })
	if position >= resumeFrom && duration > 0 && position < duration*seenShare {
		list = slices.Insert(list, 0, place{File: key, Position: position, At: now})
		list = list[:min(len(list), maxPlaces)]
	} else if len(list) == before {
		return nil
	}
	p.list = list
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return atomicfile.Write(p.path, data)
}
