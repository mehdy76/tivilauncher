// Package preferences changes the settings of the launcher that name programs, folders
// and keys. The TV and the window of the PC share it.
package preferences

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/config"
)

// Settings are those that the window of the PC edits.
type Settings struct {
	UI       config.UI `json:"ui"`
	Server   string    `json:"server"`
	ClientID string    `json:"clientId"`
	Chat     bool      `json:"chat"`
	Apps     []App     `json:"apps"`
	Startup  []Program `json:"startup"`
	// The page does not edit the address.
	Assistant config.Assistant `json:"assistant"`
	// Photos are the folders of the photos of the TV.
	Photos []string `json:"photos"`
}

// App is an application, with its arguments on one line.
type App struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Exe    string `json:"exe"`
	Args   string `json:"args"`
	View   string `json:"view"`
	URL    string `json:"url"` // of a pinned site
	Source string `json:"source"`
	Icon   string `json:"icon"`
	Hue    int    `json:"hue"`
	Hidden bool   `json:"hidden"`
}

// Program is a program to start with the launcher.
type Program struct {
	Exe  string `json:"exe"`
	Args string `json:"args"`
}

// From reads them in the settings of the launcher.
func From(l config.Launcher) Settings {
	s := Settings{
		UI: l.UI, Assistant: l.Assistant, Server: l.Jellyfin.URL, ClientID: l.Twitch.ClientID, Chat: l.Twitch.Chat,
		Apps: []App{}, Startup: lines(l.Startup), Photos: append([]string{}, l.Photos.Folders...), // never null for the page
	}
	for _, a := range l.Apps {
		s.Apps = append(s.Apps, app(a))
	}
	return s
}

func app(a config.App) App {
	return App{
		ID: a.ID, Name: a.Name, Exe: a.Exe, Args: Line(a.Args),
		View: a.View, URL: a.URL, Source: a.Source, Icon: a.Icon, Hue: a.Hue, Hidden: a.Hidden,
	}
}

func lines(list []config.Program) []Program {
	all := []Program{}
	for _, p := range list {
		all = append(all, Program{p.Exe, Line(p.Args)})
	}
	return all
}

// Missing lists the applications whose program is not there.
func Missing(s Settings) []string {
	ids := []string{}
	for _, a := range s.Apps {
		if !apps.Installed(config.App{Exe: a.Exe, View: a.View, URL: a.URL}) {
			ids = append(ids, a.ID)
		}
	}
	return ids
}

// Fields that Save refuses. The page shows the reason next to them.
const (
	FieldServer   = "server"
	FieldClientID = "clientId"
	FieldApps     = "apps"
	FieldStartup  = "startup"
	FieldPhotos   = "photos"
	FieldModel    = "model"
	FieldFile     = "file"
)

// Save only writes what differs from last: the TV may have changed the rest. It returns
// the field that it refuses, having then written nothing, or "".
func Save(path string, last, s Settings) string {
	server, err := config.Server(s.Server)
	if err != nil {
		return FieldServer
	}
	clientID := strings.TrimSpace(s.ClientID)
	if !config.ValidClientID(clientID) {
		return FieldClientID
	}
	model := strings.TrimSpace(s.Assistant.Model)
	for _, name := range []string{model, s.Assistant.ClaudeModel, s.Assistant.GroqModel} {
		if name != "" && !ValidModel(name) {
			return FieldModel
		}
	}
	folders, ok := cleaned(s.Photos)
	if !ok {
		return FieldPhotos
	}
	for _, a := range s.Apps {
		if _, err := Split(a.Args); err != nil || strings.TrimSpace(a.Name) == "" || (a.Exe == "" && a.View == "" && a.URL == "") {
			return FieldApps
		}
	}
	if !slices.ContainsFunc(s.Apps, func(a App) bool { return !a.Hidden }) {
		return FieldApps
	}
	for _, p := range s.Startup {
		if _, err := Split(p.Args); err != nil || p.Exe == "" {
			return FieldStartup
		}
	}
	err = config.EditLauncher(path, func(l *config.Launcher) error {
		change(&l.UI.Language, last.UI.Language, s.UI.Language, s.UI.Language)
		change(&l.UI.Theme, last.UI.Theme, s.UI.Theme, s.UI.Theme)
		change(&l.UI.Layout, last.UI.Layout, s.UI.Layout, s.UI.Layout)
		change(&l.UI.Keyboard, last.UI.Keyboard, s.UI.Keyboard, s.UI.Keyboard)
		change(&l.Assistant.Engine, last.Assistant.Engine, s.Assistant.Engine, s.Assistant.Engine)
		change(&l.Assistant.Model, last.Assistant.Model, s.Assistant.Model, model)
		change(&l.Assistant.ClaudeModel, last.Assistant.ClaudeModel, s.Assistant.ClaudeModel, s.Assistant.ClaudeModel)
		change(&l.Assistant.GroqModel, last.Assistant.GroqModel, s.Assistant.GroqModel, s.Assistant.GroqModel)
		change(&l.Jellyfin.URL, last.Server, s.Server, server)
		change(&l.Twitch.ClientID, last.ClientID, s.ClientID, clientID)
		change(&l.Twitch.Chat, last.Chat, s.Chat, s.Chat)
		if !slices.Equal(last.Startup, s.Startup) {
			list := merge(lines(l.Startup), last.Startup, s.Startup)
			l.Startup = nil
			for _, p := range list {
				args, _ := Split(p.Args) // checked above, or composed from the file
				l.Startup = append(l.Startup, config.Program{Exe: p.Exe, Args: args})
			}
		}
		if !slices.Equal(last.Photos, s.Photos) {
			before, _ := cleaned(last.Photos) // as they are in the file
			l.Photos.Folders = merge(l.Photos.Folders, before, folders)
		}
		if !slices.Equal(last.Apps, s.Apps) {
			l.Apps = mergeApps(l.Apps, last.Apps, s.Apps)
		}
		return nil
	})
	if err != nil {
		return FieldFile
	}
	return ""
}

func change[T comparable](field *T, last, now, value T) {
	if now != last {
		*field = value
	}
}

// merge carries out on current what went from last to now: what somebody else added
// stays, and what they removed does not come back.
func merge[T comparable](current, last, now []T) []T {
	var next []T
	for _, x := range now {
		if slices.Contains(current, x) || !slices.Contains(last, x) {
			next = append(next, x)
		}
	}
	for _, x := range current {
		if !slices.Contains(last, x) && !slices.Contains(next, x) {
			next = append(next, x)
		}
	}
	return next
}

// mergeApps does the same with the applications, field by field.
func mergeApps(current []config.App, last, now []App) []config.App {
	index := func(list []App, id string) int {
		return slices.IndexFunc(list, func(a App) bool { return a.ID == id })
	}
	merged := make(map[string]config.App)
	order := []string{}
	for _, a := range now {
		args, _ := Split(a.Args) // checked by Save
		next := config.App{
			ID: a.ID, Name: strings.TrimSpace(a.Name), Exe: a.Exe, Args: args,
			View: a.View, URL: a.URL, Source: a.Source, Icon: a.Icon, Hue: a.Hue, Hidden: a.Hidden,
		}
		before := index(last, a.ID)
		at := slices.IndexFunc(current, func(b config.App) bool { return b.ID == a.ID })
		if before >= 0 {
			if at < 0 {
				continue // removed meanwhile
			}
			was, kept := last[before], current[at]
			change(&kept.Name, was.Name, a.Name, next.Name)
			change(&kept.Exe, was.Exe, a.Exe, next.Exe)
			change(&kept.Hue, was.Hue, a.Hue, next.Hue)
			change(&kept.Hidden, was.Hidden, a.Hidden, next.Hidden)
			if a.Args != was.Args {
				kept.Args = args
			}
			next = kept
		}
		merged[a.ID] = next
		order = append(order, a.ID)
	}
	ids := func(list []App) (all []string) {
		for _, a := range list {
			if index(last, a.ID) >= 0 && index(now, a.ID) >= 0 {
				all = append(all, a.ID)
			}
		}
		return all
	}
	moved := !slices.Equal(ids(last), ids(now))
	var list []config.App
	put := func(id string) {
		if a, ok := merged[id]; ok {
			list = append(list, a)
			delete(merged, id)
		}
	}
	if moved {
		for _, id := range order {
			put(id)
		}
	}
	for _, a := range current {
		if index(last, a.ID) < 0 && index(now, a.ID) < 0 {
			list = append(list, a) // added meanwhile
		}
		put(a.ID)
	}
	for _, id := range order {
		put(id)
	}
	return list
}

// Line puts arguments on one line, that Split cuts again.
func Line(args []string) string { return windows.ComposeCommandLine(args) }

// Split cuts a line of arguments the way Windows programs do.
func Split(line string) ([]string, error) {
	if strings.TrimSpace(line) == "" {
		return nil, nil // Windows would give the path of this program
	}
	// The first word follows other rules, being a program.
	words, err := windows.DecomposeCommandLine("x " + line)
	if err != nil {
		return nil, err
	}
	return words[1:], nil
}

// cleaned leaves out the empty lines and the same folder twice.
func cleaned(list []string) (folders []string, ok bool) {
	for _, path := range list {
		if strings.Trim(path, ` "`) == "" {
			continue
		}
		folder, ok := Folder(path)
		if !ok {
			return nil, false
		}
		if !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	return folders, true
}

// Folder cleans the path of a folder, as pasted from the Explorer, which may quote it.
// ok is false when it is not a whole one.
func Folder(path string) (clean string, ok bool) {
	path = strings.Trim(strings.TrimSpace(path), `"`)
	if !filepath.IsAbs(path) {
		return "", false
	}
	return filepath.Clean(path), true
}

var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

// ValidModel reports whether name can be the one of a model of the assistant.
func ValidModel(name string) bool { return modelName.MatchString(name) }
