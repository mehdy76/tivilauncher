// Package radio keeps the Internet radio stations: which one should be heard, the
// favourites and the last one. The page plays the stream; nothing here makes a
// sound, nor asks anything of the network.
package radio

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"os"
	"slices"
	"sync"

	"tivilauncher/internal/atomicfile"
)

// Station is a live stream.
type Station struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Hue       int    `json:"hue"` // of its tile
	Favourite bool   `json:"favourite"`
}

// State is what the page shows and plays. It is mirrored in
// frontend/src/types.ts.
type State struct {
	Stations []Station `json:"stations"` // favourites first, never null
	Playing  string    `json:"playing"`  // the ID of the one to hear, or ""
	Last     string    `json:"last"`
}

// Custom is a station that the user added to the settings.
type Custom struct{ Name, URL string }

// builtIn are the streams that the broadcasters serve to any player. A server
// must let pages read it (CORS), or the sound takes a minute to start.
var builtIn = []Station{
	{ID: "franceinter", Name: "France Inter", URL: radioFrance + "franceinter-midfi.mp3", Hue: 20},
	{ID: "franceinfo", Name: "franceinfo", URL: radioFrance + "franceinfo-midfi.mp3", Hue: 75},
	{ID: "fip", Name: "FIP", URL: radioFrance + "fip-midfi.mp3", Hue: 350},
	{ID: "francemusique", Name: "France Musique", URL: radioFrance + "francemusique-midfi.mp3", Hue: 310},
	{ID: "franceculture", Name: "France Culture", URL: radioFrance + "franceculture-midfi.mp3", Hue: 290},
	{ID: "mouv", Name: "Mouv’", URL: radioFrance + "mouv-midfi.mp3", Hue: 130},
	{ID: "ici-paris", Name: "ICI Paris", URL: radioFrance + "fb1071-midfi.mp3", Hue: 250},
	{ID: "rfi", Name: "RFI Monde", URL: "https://rfimonde64k.ice.infomaniak.ch/rfimonde-64.mp3", Hue: 45},
	{ID: "tsfjazz", Name: "TSF Jazz", URL: "https://tsfjazz.ice.infomaniak.ch/tsfjazz-high.mp3", Hue: 185},
	{ID: "nova", Name: "Radio Nova", URL: "https://novazz.ice.infomaniak.ch/novazz-128.mp3", Hue: 160},
	{ID: "classique", Name: "Radio Classique", URL: "https://radioclassique.ice.infomaniak.ch/radioclassique-high.mp3", Hue: 100},
}

const radioFrance = "https://icecast.radiofrance.fr/"

// kept is what survives a restart.
type kept struct {
	Favourites []string `json:"favourites"`
	Last       string   `json:"last"`
}

// Radio is safe for concurrent use.
type Radio struct {
	mu       sync.Mutex
	file     string
	stations []Station
	kept     kept
	playing  string
}

// New reads what was kept in file. On error the radio works all the same, without
// favourites.
func New(file string, custom []Custom) (*Radio, error) {
	r := &Radio{file: file, stations: slices.Clone(builtIn)}
	for _, c := range custom {
		sum := crc32.ChecksumIEEE([]byte(c.URL))
		id := fmt.Sprintf("custom-%08x", sum)
		if r.find(id) < 0 {
			r.stations = append(r.stations, Station{ID: id, Name: c.Name, URL: c.URL, Hue: int(sum % 360)})
		}
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &r.kept)
	}
	return r, err
}

func (r *Radio) find(id string) int {
	return slices.IndexFunc(r.stations, func(s Station) bool { return s.ID == id })
}

// State returns a copy.
func (r *Radio) State() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return State{Stations: r.sorted(), Playing: r.playing, Last: r.kept.Last}
}

// sorted needs r.mu.
func (r *Radio) sorted() []Station {
	var first, rest []Station
	for _, s := range r.stations {
		if s.Favourite = slices.Contains(r.kept.Favourites, s.ID); s.Favourite {
			first = append(first, s)
		} else {
			rest = append(rest, s)
		}
	}
	return append(append([]Station{}, first...), rest...)
}

// Play chooses the station to hear: "" for the last one, or else the first. The
// error tells that it will not be remembered, unless the station is unknown.
func (r *Radio) Play(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if id == "" {
		if id = r.kept.Last; r.find(id) < 0 {
			id = r.sorted()[0].ID
		}
	}
	if r.find(id) < 0 {
		return ErrUnknown
	}
	r.playing = id
	if r.kept.Last == id {
		return nil
	}
	r.kept.Last = id
	return r.save()
}

// ErrUnknown is a station that does not exist.
var ErrUnknown = errors.New("unknown station")

// Stop reports whether a station was playing.
func (r *Radio) Stop() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.playing != ""
	r.playing = ""
	return was
}

// Playing reports whether a station should be heard.
func (r *Radio) Playing() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.playing != ""
}

// SetFavourite puts a station first, or back.
func (r *Radio) SetFavourite(id string, favourite bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.find(id) < 0 {
		return ErrUnknown
	}
	list := slices.DeleteFunc(slices.Clone(r.kept.Favourites), func(other string) bool { return other == id })
	if favourite {
		list = append(list, id)
	}
	r.kept.Favourites = list
	return r.save()
}

// save needs r.mu.
func (r *Radio) save() error {
	data, err := json.Marshal(r.kept)
	if err != nil {
		return err
	}
	return atomicfile.Write(r.file, data)
}
