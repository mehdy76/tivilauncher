// Package files lets the TV, and the phones that the user allows, look through the disks
// and the folders of the PC. It renames, deletes to the recycle bin, and takes what a
// phone sends. It never opens a file, nor replaces one with another.
package files

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"tivilauncher/internal/module"
)

// forPhones starts the methods that are for phones. Each one looks at what they may see.
const forPhones = "phone-"

// Module is the explorer, for the core. It has no tool for the assistant: a model does
// not need the names of the files.
var Module = module.Module{
	ID: "files", Name: "Fichiers", Hue: 135,
	Settings: func() module.Settings { return &Settings{} },
	Orders: []module.Order{{
		Groups: [][]string{strings.Fields("fichier fichiers explorateur files explorer")},
		Fillers: strings.Fields("ouvre ouvrir lance montre affiche voir va vas sur dans a mes les la le l des de du d " +
			"moi open show me my the of go to file"),
		Number: func([]string, time.Time) int { return 0 },
	}},
	Phone: []string{"phone-start", "phone-drive", "phone-list", "phone-offer", "phone-room", "phone-rename", "phone-delete"},
	New: func(host module.Host) module.Service {
		s := newService(windowsSystem{})
		s.pictures = host.Pictures
		return &hosted{service: s, host: host}
	},
}

// Settings are the favourite folders, in the order they were added, and whether the
// phones may look through the files.
type Settings struct {
	Favourites []string `json:"favourites,omitempty"`
	Phones     bool     `json:"phones,omitempty"`
}

// maxFavourites fit in the first screen without hiding the drives too far below.
const maxFavourites = 24

// Validate implements module.Settings. Whether a folder may be listed is looked at each
// time that it is: its drive may be away for now.
func (s *Settings) Validate() error {
	if len(s.Favourites) > maxFavourites {
		return fmt.Errorf("favourites: expected %d folders at most", maxFavourites)
	}
	for _, path := range s.Favourites {
		if _, err := volumeOf(path); err != nil {
			return errors.New(`favourites: expected paths such as D:\Films`)
		}
	}
	return nil
}

// hosted is the service, in the launcher.
type hosted struct {
	service *service
	host    module.Host
	saving  sync.Mutex

	mu      sync.Mutex
	changes int
}

func (*hosted) Run(ctx context.Context) { <-ctx.Done() }

// State is told to the phones too: it has no name of a file. The page asks for what it
// shows.
type State struct {
	Phones bool `json:"phones"` // they may look through the files
	// Changes grows when a phone changes something, for the TV to look again.
	Changes int `json:"changes"`
}

// State implements module.Service.
func (h *hosted) State() any {
	phones := h.settings().Phones
	h.mu.Lock()
	defer h.mu.Unlock()
	return State{Phones: phones, Changes: h.changes}
}

func (h *hosted) changed() {
	h.mu.Lock()
	h.changes++
	h.mu.Unlock()
	h.host.Changed()
}

func (*hosted) Tool(string) module.Tool { return module.Tool{} }

var errPhonesOff = errors.New("files: phones are not allowed")

// Call implements module.Service.
func (h *hosted) Call(ctx context.Context, method string, argument json.RawMessage) (any, error) {
	var a struct {
		Path    string `json:"path"`
		Hidden  bool   `json:"hidden"`
		On      bool   `json:"on"`
		Name    string `json:"name"`
		Forever bool   `json:"forever"`
		Size    int64  `json:"size"`
	}
	if len(argument) > 0 {
		if err := json.Unmarshal(argument, &a); err != nil {
			return nil, err
		}
	}
	method, phone := strings.CutPrefix(method, forPhones)
	if phone && !h.settings().Phones {
		return nil, errPhonesOff
	}
	switch method {
	case "start":
		return h.start(phone), nil
	case "drive":
		return h.service.drive(ctx, a.Path), nil
	case "list":
		var listing Listing
		if phone {
			listing = h.service.listForPhone(ctx, a.Path)
		} else {
			listing = h.service.list(ctx, a.Path, a.Hidden, false)
		}
		if listing.Status == Failed { // the others are ordinary, and the log does not need names
			h.host.Log.Warn("cannot list a folder", "error", listing.cause)
		}
		return listing, nil
	case "rename":
		status := h.service.rename(ctx, a.Path, a.Name, phone)
		if status == Ready {
			h.moved(a.Path, a.Name)
		}
		return h.done("renamed", status, phone), nil
	case "delete":
		status := h.service.remove(ctx, a.Path, a.Forever, phone)
		if status == Ready {
			h.moved(a.Path, "")
		}
		return h.done("deleted", status, phone), nil
	}
	switch {
	case phone && method == "offer":
		return h.service.offer(ctx, a.Path), nil
	case phone && method == "room":
		return h.service.room(ctx, a.Path, a.Name, a.Size), nil
	case !phone && method == "check":
		return h.service.check(ctx, a.Path), nil
	case !phone && method == "cover":
		return h.service.cover(ctx, a.Path), nil
	case !phone && method == "taken":
		return h.service.taken(ctx, a.Path), nil
	case !phone && method == "favourite":
		return h.favourite(a.Path, a.On)
	case !phone && method == "phones":
		h.saving.Lock()
		defer h.saving.Unlock()
		h.host.Save(&Settings{Favourites: h.settings().Favourites, Phones: a.On})
		h.host.Changed()
		return nil, nil
	}
	return nil, fmt.Errorf("files: unknown method %q", method)
}

// done logs a change without the name of the file, and tells the TV when a phone did it.
func (h *hosted) done(what string, status Status, phone bool) Status {
	h.host.Log.Info("a file was to be "+what, "status", status, "phone", phone)
	if phone && status == Ready {
		h.changed()
	}
	return status
}

// Give implements module.Exchanger.
func (h *hosted) Give(ctx context.Context, ticket string) (*os.File, error) {
	if !h.settings().Phones {
		return nil, errPhonesOff
	}
	return h.service.give(ctx, ticket)
}

// Watchable implements module.Watcher.
func (h *hosted) Watchable(ctx context.Context, path string) (string, error) {
	if !h.settings().Phones {
		return "", errPhonesOff
	}
	if status := h.service.look(ctx, path); status != Ready {
		return string(status), nil
	}
	if kindOf(path) != Video {
		return string(Failed), nil
	}
	return "", nil
}

// Taken is what became of a file that a phone sent.
type Taken struct {
	Status Status `json:"status"`
	Name   string `json:"name"` // not the one it came with when that one was taken
}

// Take implements module.Exchanger.
func (h *hosted) Take(ctx context.Context, sent module.Sent) (any, error) {
	if !h.settings().Phones {
		return nil, errPhonesOff
	}
	name, status, err := h.service.take(ctx, sent)
	if err != nil {
		h.host.Log.Warn("a file of a phone was not kept", "status", status, "error", err)
	}
	if status == Ready {
		h.changed()
	}
	return Taken{status, name}, nil
}

func (h *hosted) settings() Settings {
	if saved, ok := h.host.Settings().(*Settings); ok {
		return *saved
	}
	return Settings{}
}

// moved follows a favourite that was renamed, or was in a folder that was. Without a
// name, it was deleted.
func (h *hosted) moved(path, name string) {
	h.saving.Lock()
	defer h.saving.Unlock()
	saved := h.settings()
	if !slices.ContainsFunc(saved.Favourites, func(f string) bool { return under(f, path) }) {
		return
	}
	var list []string
	for _, favourite := range saved.Favourites {
		if !under(favourite, path) {
			list = append(list, favourite)
		} else if name != "" {
			list = append(list, filepath.Join(filepath.Dir(path), name)+favourite[len(path):])
		}
	}
	saved.Favourites = list
	h.host.Save(&saved)
}

func (h *hosted) start(phone bool) Start {
	start := h.service.start()
	if !phone {
		start.Photos = h.service.chosen()
	}
	// One of a share that was chosen for the photos, and is not any more, comes back with it.
	start.Favourites = slices.DeleteFunc(append([]string{}, h.settings().Favourites...), func(path string) bool {
		_, err := h.service.allowed(path, phone)
		return err != nil
	})
	return start
}

// favourite adds or removes a folder, and answers like "start". Only the settings of
// the launcher change, never the folder. One whose drive is away can still be removed.
func (h *hosted) favourite(path string, on bool) (Start, error) {
	h.saving.Lock()
	defer h.saving.Unlock()
	same := func(other string) bool { return strings.EqualFold(other, path) }
	saved := h.settings()
	list := saved.Favourites
	switch found := slices.ContainsFunc(list, same); {
	case on && !found:
		if _, err := h.service.allowed(path, false); err != nil {
			return Start{}, err
		}
		if len(list) >= maxFavourites {
			return Start{}, errors.New("files: too many favourites")
		}
		h.host.Save(&Settings{Favourites: append(slices.Clone(list), path), Phones: saved.Phones})
	case !on && found:
		h.host.Save(&Settings{Favourites: slices.DeleteFunc(slices.Clone(list), same), Phones: saved.Phones})
	}
	return h.start(false), nil
}
