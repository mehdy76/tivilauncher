package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/config"
	"tivilauncher/internal/preferences"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/twitch"
	"tivilauncher/internal/youtube"
)

// PCSettings are the settings that name programs, folders and keys. The page asks for
// them when it shows them: a Snapshot also goes to phones and to the logs of the page.
// No secret is ever in there.
type PCSettings struct {
	Name      string `json:"name"` // of the PC
	Installed bool   `json:"installed"`
	Boots     bool   `json:"boots"` // this account starts on the launcher
	// Pending: something saved only applies once the launcher has started again.
	Pending bool `json:"pending"`
	// Keys tells which engines have a key.
	Keys           map[string]bool       `json:"keys"`
	YouTube        bool                  `json:"youtube"` // an identifier of the user is kept
	BuiltInYouTube bool                  `json:"builtInYouTube"`
	ClientID       string                `json:"clientId"` // for Twitch, not a secret
	BuiltInTwitch  bool                  `json:"builtInTwitch"`
	Apps           []preferences.App     `json:"apps"`
	Startup        []preferences.Program `json:"startup"`
	Photos         []string              `json:"photos"`
}

// PCSettings returns them.
func (l *Launcher) PCSettings() PCSettings {
	l.mu.Lock()
	s, pending := preferences.From(l.cfg), l.pending
	l.mu.Unlock()
	name, _ := os.Hostname()
	return PCSettings{
		Name: name, Installed: preferences.Installed(), Boots: preferences.Boots(), Pending: pending,
		Keys: l.secrets.Keys(), YouTube: l.secrets.YouTube(), BuiltInYouTube: youtube.BuiltIn().Valid(),
		ClientID: s.ClientID, BuiltInTwitch: twitch.BuiltInClientID != "",
		Apps: s.Apps, Startup: s.Startup, Photos: s.Photos,
	}
}

// Why a change is refused. The page has the words.
const (
	changeInvalid = "invalid"
	changeUnsaved = "unsaved"
	changeLast    = "last" // no application would be left on the home screen
)

var (
	errInvalid = errors.New("this setting cannot have this value")
	errLast    = errors.New("at least one application must show")
)

// change applies to the settings in use, then to the file. It is all or nothing: what
// it takes to type them again is worse than being told at once.
func (l *Launcher) change(name string, change func(*config.Launcher) error) string {
	l.mu.Lock()
	next := l.cfg
	next.Apps, next.Startup = slices.Clone(next.Apps), slices.Clone(next.Startup) // others may be reading them
	next.Photos.Folders = slices.Clone(next.Photos.Folders)
	err := change(&next)
	if err == nil {
		if err = l.save(name, change); err == nil {
			l.cfg = next
		}
		delete(l.unsaved, name) // the page says it itself
	}
	l.mu.Unlock()
	l.publish()
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errInvalid):
		return changeInvalid
	case errors.Is(err, errLast):
		return changeLast
	}
	return changeUnsaved
}

// changeApps does the same with the applications, and closes the one of closing, if any,
// before its program changes.
func (l *Launcher) changeApps(closing string, change func([]config.App) ([]config.App, error)) string {
	refused := l.change("apps", func(c *config.Launcher) error {
		list, err := change(c.Apps)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(list, func(a config.App) bool { return !a.Hidden && !l.absent(a) }) {
			return errLast
		}
		c.Apps = list
		return nil
	})
	if refused == "" {
		if closing != "" {
			l.closed(closing)
		}
		list, installed := l.programs(l.appList())
		l.installedMu.Lock()
		l.installed = installed
		l.installedMu.Unlock()
		l.apps.Replace(list)
		l.publish()
	}
	return refused
}

// programs are the applications that Windows runs, and those of list that are there.
func (l *Launcher) programs(list []config.App) (all []config.App, installed map[string]bool) {
	all, installed = slices.Clone(l.external), make(map[string]bool)
	for _, app := range list {
		installed[app.ID] = apps.Installed(app)
		if app.Exe != "" {
			all = append(all, app)
		}
	}
	return all, installed
}

// has reports whether the program of an application is there.
func (l *Launcher) has(id string) bool {
	l.installedMu.Lock()
	defer l.installedMu.Unlock()
	return l.installed[id]
}

// ChangeApp gives an application another name, hue, program ("exe") or arguments
// ("args"). One whose program changes is closed first. It returns why it cannot, or "".
func (l *Launcher) ChangeApp(id, field, value string) string {
	value = strings.TrimSpace(value)
	set, err := appField(field, value)
	if err != nil {
		return changeInvalid
	}
	closing := ""
	if field == "exe" {
		closing = id
	}
	return l.changeApps(closing, func(list []config.App) ([]config.App, error) {
		i := slices.IndexFunc(list, func(a config.App) bool { return a.ID == id })
		if i < 0 || (field == "exe" || field == "args") && list[i].Exe == "" {
			return nil, errInvalid
		}
		set(&list[i])
		return list, nil
	})
}

func appField(field, value string) (set func(*config.App), err error) {
	switch field {
	case "name":
		if value == "" {
			return nil, errInvalid
		}
		return func(a *config.App) { a.Name = value }, nil
	case "exe":
		if value == "" {
			return nil, errInvalid
		}
		return func(a *config.App) { a.Exe = value }, nil
	case "args":
		args, err := preferences.Split(value)
		return func(a *config.App) { a.Args = args }, err
	case "hue":
		hue, err := strconv.Atoi(value)
		if err != nil || hue < 0 || hue > 359 {
			return nil, errInvalid
		}
		return func(a *config.App) { a.Hue = hue }, nil
	}
	return nil, errInvalid
}

// AddApp puts a program on the home screen, last. The page proposes its identifier. It
// returns why it cannot, or "".
func (l *Launcher) AddApp(app preferences.App) string {
	args, err := preferences.Split(app.Args)
	if err != nil || app.Exe == "" || app.View != "" || app.URL != "" || strings.TrimSpace(app.Name) == "" {
		return changeInvalid
	}
	return l.changeApps("", func(list []config.App) ([]config.App, error) {
		id := app.ID
		for n := 2; slices.ContainsFunc(list, func(a config.App) bool { return a.ID == id }); n++ {
			id = fmt.Sprintf("%s-%d", app.ID, n)
		}
		return append(list, config.App{ID: id, Name: strings.TrimSpace(app.Name), Exe: app.Exe, Args: args, Hue: app.Hue}), nil
	})
}

// RemoveApp takes an application or a site out of the launcher, not out of the PC.
// Those that come with the launcher can only be hidden. It returns why it cannot, or "".
func (l *Launcher) RemoveApp(id string) string {
	return l.changeApps(id, func(list []config.App) ([]config.App, error) {
		i := slices.IndexFunc(list, func(a config.App) bool { return a.ID == id })
		if i < 0 || list[i].View != "" || list[i].Icon != "" {
			return nil, errInvalid
		}
		return slices.Delete(list, i, i+1), nil
	})
}

// SortApps sorts all the applications, hidden ones included. One that ids does not know
// comes last. It returns why it cannot, or "".
func (l *Launcher) SortApps(ids []string) string {
	rank := func(a config.App) int {
		if i := slices.Index(ids, a.ID); i >= 0 {
			return i
		}
		return len(ids)
	}
	return l.changeApps("", func(list []config.App) ([]config.App, error) {
		slices.SortStableFunc(list, func(a, b config.App) int { return cmp.Compare(rank(a), rank(b)) })
		return list, nil
	})
}

// ChangeStartup replaces a program that starts with the launcher. An empty one adds or
// removes the other. It applies at the next logon, and returns why it cannot, or "".
func (l *Launcher) ChangeStartup(from, to preferences.Program) string {
	args, err := preferences.Split(to.Args)
	if err != nil {
		return changeInvalid
	}
	return l.change("startup", func(c *config.Launcher) error {
		same := func(p config.Program) bool {
			return p.Exe == from.Exe && preferences.Line(p.Args) == from.Args
		}
		var ok bool
		c.Startup, ok = replaced(c.Startup, from.Exe != "", same, to.Exe != "", config.Program{Exe: to.Exe, Args: args})
		if !ok {
			return errInvalid
		}
		return nil
	})
}

// ChangePhotoFolder does the same with the folders of the photos. It applies once the
// launcher has started again.
func (l *Launcher) ChangePhotoFolder(from, to string) string {
	if to != "" {
		folder, ok := preferences.Folder(to)
		if !ok {
			return changeInvalid
		}
		to = folder
	}
	refused := l.change("photos", func(c *config.Launcher) error {
		put := to != "" && !slices.Contains(c.Photos.Folders, to)
		var ok bool
		c.Photos.Folders, ok = replaced(c.Photos.Folders, from != "", func(f string) bool { return f == from }, put, to)
		if !ok {
			return errInvalid
		}
		return nil
	})
	l.wait(refused)
	return refused
}

// replaced returns the list without what is replaced, and with what is put. ok is false
// when there was nothing to replace.
func replaced[T any](list []T, replace bool, old func(T) bool, put bool, item T) (next []T, ok bool) {
	at := len(list)
	if replace {
		if at = slices.IndexFunc(list, old); at < 0 {
			return nil, false
		}
		list = slices.Delete(list, at, at+1)
	}
	if put {
		list = slices.Insert(list, at, item)
	}
	return list, true
}

// wait notes what only applies once the launcher has started again.
func (l *Launcher) wait(refused string) {
	if refused != "" {
		return
	}
	l.mu.Lock()
	l.pending = true
	l.mu.Unlock()
}

// SaveKey keeps the key of the user for an engine of the assistant, encrypted for this
// account: the next question uses it. It returns why it cannot, or "".
func (l *Launcher) SaveKey(engine, key string) string { return l.secrets.SaveKey(engine, key) }

// ForgetKey deletes it, and tells whether it is gone.
func (l *Launcher) ForgetKey(engine string) bool { return l.secrets.ForgetKey(engine) }

// SaveYouTubeClient keeps the identifier that the user made on Google Cloud. It applies
// once the launcher has started again. It returns why it cannot, or "".
func (l *Launcher) SaveYouTubeClient(id, secret string) string {
	refused := l.secrets.SaveYouTube(id, secret)
	l.clientSaved(refused == "")
	return refused
}

// ForgetYouTubeClient deletes it, and tells whether it is gone.
func (l *Launcher) ForgetYouTubeClient() bool {
	gone := l.secrets.ForgetYouTube()
	l.clientSaved(gone)
	return gone
}

// clientSaved keeps the launcher from starting again by itself, as it does when the
// window of the PC changed the file: the page asks first.
func (l *Launcher) clientSaved(ok bool) {
	if !ok {
		return
	}
	l.mu.Lock()
	l.clientTime, l.pending = modified(l.youtubeFile), true
	l.mu.Unlock()
}

// SetTwitchClient changes the identifier for Twitch, empty for the built-in one. It
// applies once the launcher has started again. It returns why it cannot, or "".
func (l *Launcher) SetTwitchClient(id string) string {
	id = strings.TrimSpace(id)
	if !config.ValidClientID(id) {
		return changeInvalid
	}
	refused := l.change("clientId", func(c *config.Launcher) error {
		c.Twitch.ClientID = id
		return nil
	})
	l.wait(refused)
	return refused
}

// AssistantModels are those that the assistant may use, and those that Ollama has. It
// starts Ollama if needed.
func (l *Launcher) AssistantModels(ctx context.Context) preferences.Models {
	return preferences.ListModels(ctx, l.ollamaAddress())
}

func (l *Launcher) ollamaAddress() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cfg.Assistant.Address
}

// DownloadModel gets a model of Ollama, and tells whether it could. The page may cancel
// the call; asking again resumes it.
func (l *Launcher) DownloadModel(ctx context.Context, model string) bool {
	if !preferences.ValidModel(strings.TrimSpace(model)) || !l.download.Run(ctx, l.ollamaAddress(), model) {
		return false
	}
	l.findModels()
	return true
}

// DownloadProgress is a percentage, 0 when unknown.
func (l *Launcher) DownloadProgress() int64 { return l.download.Progress() }

// SetBoots makes this account start on the launcher, or on the desktop, from its next
// logon. It returns why it cannot, or "".
func (l *Launcher) SetBoots(on bool) string {
	refused := l.setBoots(on)
	l.log.Info("where the session starts", "launcher", on, "refused", refused)
	return refused
}

// Uninstall removes the programs, this one included, after Windows has asked for the
// administrator rights. The settings of the account stay.
func (l *Launcher) Uninstall() string {
	result := l.uninstall()
	l.log.Info("uninstall", "result", result)
	return result
}

// ResetSettings puts the settings file aside and starts again with the defaults. It
// returns why it cannot, or "".
func (l *Launcher) ResetSettings() string {
	l.mu.Lock()
	err := preferences.Reset(l.configPath)
	l.mu.Unlock()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		l.log.Error("cannot reset the settings", "error", err)
		return changeUnsaved
	}
	l.log.Info("the settings were reset, starting again")
	l.quit(shell.ExitRestart)
	return ""
}

// Restart starts the launcher again, for what was saved to apply.
func (l *Launcher) Restart() { l.quit(shell.ExitRestart) }
