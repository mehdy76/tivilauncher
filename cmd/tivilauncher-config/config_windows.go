package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/assistant"
	"tivilauncher/internal/config"
	"tivilauncher/internal/elevate"
	"tivilauncher/internal/jellyfin"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/secret"
	"tivilauncher/internal/setup"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/twitch"
	"tivilauncher/internal/update"
	"tivilauncher/internal/youtube"
)

// Config is what the page can do.
type Config struct {
	path   string
	key    secret.File // of Claude, never given to the page
	google secret.File // the identifier for YouTube, the same
	window *application.WebviewWindow
	// percent of the model being downloaded.
	percent atomic.Int64

	mu   sync.Mutex // held while the file is read or written
	last Settings   // what the page and the file last agreed on
}

// Settings are those that the page edits.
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

// State is everything that the page shows.
type State struct {
	Settings Settings `json:"settings"`
	Broken   bool     `json:"broken"` // the file cannot be read, these are the defaults
	Missing  []string `json:"missing"`
	Version  string   `json:"version"`
	// BuiltInTwitch tells that no identifier is needed.
	BuiltInTwitch bool `json:"builtInTwitch"`
	Installed     bool `json:"installed"`
	Boots         bool `json:"boots"`     // this account starts on the launcher
	ClaudeKey     bool `json:"claudeKey"` // one is kept
	YouTube       bool `json:"youtube"`   // an identifier is kept
	// BuiltInYouTube tells that one is not needed.
	BuiltInYouTube bool `json:"builtInYouTube"`
}

// State reads it.
func (c *Config) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, err := config.LoadLauncher(c.path)
	broken := err != nil && !errors.Is(err, fs.ErrNotExist)
	if err != nil {
		l = config.DefaultLauncher()
	}
	settings := fromLauncher(l)
	c.last = settings
	boots, _ := shell.Enabled()
	key, err := c.key.Load() // one that cannot be read has to be entered again
	google, _ := youtube.LoadCredentials(c.google)
	return State{
		Settings: settings, Broken: broken, Missing: missing(settings), Version: update.Version,
		BuiltInTwitch: twitch.BuiltInClientID != "", Installed: installed(), Boots: boots,
		ClaudeKey: err == nil && len(key) > 0, YouTube: google.Valid(), BuiltInYouTube: youtube.BuiltIn().Valid(),
	}
}

func fromLauncher(l config.Launcher) Settings {
	s := Settings{
		UI: l.UI, Assistant: l.Assistant, Server: l.Jellyfin.URL, ClientID: l.Twitch.ClientID, Chat: l.Twitch.Chat,
		Apps: []App{}, Startup: []Program{}, Photos: append([]string{}, l.Photos.Folders...), // never null for the page
	}
	for _, a := range l.Apps {
		s.Apps = append(s.Apps, App{
			ID: a.ID, Name: a.Name, Exe: a.Exe, Args: windows.ComposeCommandLine(a.Args),
			View: a.View, URL: a.URL, Source: a.Source, Icon: a.Icon, Hue: a.Hue, Hidden: a.Hidden,
		})
	}
	for _, p := range l.Startup {
		s.Startup = append(s.Startup, Program{p.Exe, windows.ComposeCommandLine(p.Args)})
	}
	return s
}

func installed() bool {
	dir, err := programs.Dir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, programs.Bridge))
	return err == nil
}

// missing lists the applications whose program is not there.
func missing(s Settings) []string {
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
	fieldServer   = "server"
	fieldClientID = "clientId"
	fieldApps     = "apps"
	fieldStartup  = "startup"
	fieldPhotos   = "photos"
	fieldModel    = "model"
	fieldFile     = "file"
)

// Saved is the result of Save.
type Saved struct {
	Refused string   `json:"refused"` // a field, empty when everything is saved
	Missing []string `json:"missing"`
}

// Save writes the settings, or nothing if one is refused.
func (c *Config) Save(s Settings) Saved {
	c.mu.Lock()
	defer c.mu.Unlock()
	refused := save(c.path, c.last, s)
	if refused == "" {
		c.last = s
	}
	return Saved{Refused: refused, Missing: missing(s)}
}

// save only writes what differs from last: the TV may have changed the rest.
func save(path string, last, s Settings) string {
	server, err := config.Server(s.Server)
	if err != nil {
		return fieldServer
	}
	clientID := strings.TrimSpace(s.ClientID)
	if !config.ValidClientID(clientID) {
		return fieldClientID
	}
	model, claudeModel := strings.TrimSpace(s.Assistant.Model), s.Assistant.ClaudeModel
	for _, name := range []string{model, claudeModel} {
		if name != "" && !modelName.MatchString(name) {
			return fieldModel
		}
	}
	var folders []string
	for _, folder := range s.Photos {
		// As pasted from the Explorer, which may quote it.
		if folder = strings.Trim(strings.TrimSpace(folder), `"`); folder == "" {
			continue
		}
		if !filepath.IsAbs(folder) {
			return fieldPhotos
		}
		if folder = filepath.Clean(folder); !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	list := make([]config.App, 0, len(s.Apps))
	shown := false
	for _, a := range s.Apps {
		args, err := split(a.Args)
		if err != nil || strings.TrimSpace(a.Name) == "" || (a.Exe == "" && a.View == "" && a.URL == "") {
			return fieldApps
		}
		shown = shown || !a.Hidden
		list = append(list, config.App{
			ID: a.ID, Name: strings.TrimSpace(a.Name), Exe: a.Exe, Args: args,
			View: a.View, URL: a.URL, Source: a.Source, Icon: a.Icon, Hue: a.Hue, Hidden: a.Hidden,
		})
	}
	if !shown {
		return fieldApps
	}
	var startup []config.Program
	for _, p := range s.Startup {
		args, err := split(p.Args)
		if err != nil || p.Exe == "" {
			return fieldStartup
		}
		startup = append(startup, config.Program{Exe: p.Exe, Args: args})
	}
	err = config.EditLauncher(path, func(l *config.Launcher) error {
		change(&l.UI.Language, last.UI.Language, s.UI.Language, s.UI.Language)
		change(&l.UI.Theme, last.UI.Theme, s.UI.Theme, s.UI.Theme)
		change(&l.UI.Layout, last.UI.Layout, s.UI.Layout, s.UI.Layout)
		change(&l.UI.Keyboard, last.UI.Keyboard, s.UI.Keyboard, s.UI.Keyboard)
		change(&l.Assistant.Engine, last.Assistant.Engine, s.Assistant.Engine, s.Assistant.Engine)
		change(&l.Assistant.Model, last.Assistant.Model, s.Assistant.Model, model)
		change(&l.Assistant.ClaudeModel, last.Assistant.ClaudeModel, s.Assistant.ClaudeModel, claudeModel)
		change(&l.Jellyfin.URL, last.Server, s.Server, server)
		change(&l.Twitch.ClientID, last.ClientID, s.ClientID, clientID)
		change(&l.Twitch.Chat, last.Chat, s.Chat, s.Chat)
		if !slices.Equal(last.Startup, s.Startup) {
			l.Startup = startup
		}
		if !slices.Equal(last.Photos, s.Photos) {
			l.Photos.Folders = folders
		}
		if !slices.Equal(last.Apps, s.Apps) {
			for i, a := range s.Apps {
				current := slices.IndexFunc(l.Apps, func(b config.App) bool { return b.ID == a.ID })
				if current >= 0 && slices.Contains(last.Apps, a) {
					list[i] = l.Apps[current]
				}
			}
			l.Apps = list
		}
		return nil
	})
	if err != nil {
		return fieldFile
	}
	return ""
}

func change[T comparable](field *T, last, now, value T) {
	if now != last {
		*field = value
	}
}

// split cuts a line of arguments the way Windows programs do.
func split(line string) ([]string, error) {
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

var (
	modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)
	// A key is one word of visible ASCII characters.
	claudeKey = regexp.MustCompile(`^[!-~]{8,512}$`)
)

// Reasons why SaveClaudeKey and SaveYouTube refuse.
const (
	keyInvalid = "invalid"
	keyFailed  = "failed"
)

// SaveClaudeKey keeps the key of the user, encrypted for this account. It
// returns why it cannot, or "".
func (c *Config) SaveClaudeKey(key string) string {
	key = strings.TrimSpace(key)
	if !claudeKey.MatchString(key) {
		return keyInvalid
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key.Save([]byte(key)) != nil {
		return keyFailed
	}
	return ""
}

// ForgetClaudeKey deletes it, and tells whether it is gone.
func (c *Config) ForgetClaudeKey() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.key.Delete() == nil
}

// SaveYouTube keeps the identifier that the user made on Google Cloud, encrypted
// for this account. It returns why it cannot, or "".
func (c *Config) SaveYouTube(clientID, clientSecret string) string {
	credentials := youtube.Credentials{ClientID: strings.TrimSpace(clientID), ClientSecret: strings.TrimSpace(clientSecret)}
	if !credentials.Valid() {
		return keyInvalid
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if credentials.Save(c.google) != nil {
		return keyFailed
	}
	return ""
}

// ForgetYouTube deletes it, and tells whether it is gone.
func (c *Config) ForgetYouTube() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.google.Delete() == nil
}

// Models are what the page proposes.
type Models struct {
	Ollama []assistant.Advised `json:"ollama"`
	Claude []assistant.Advised `json:"claude"`
	// Downloaded are the models of Ollama, null when Code tells why it did not say.
	Downloaded []string       `json:"downloaded"`
	Code       assistant.Code `json:"code"`
}

// Models asks Ollama for its own, and starts it if needed.
func (c *Config) Models(ctx context.Context) Models {
	m := Models{Ollama: assistant.OllamaModels, Claude: assistant.ClaudeModels}
	var err error
	if m.Downloaded, err = assistant.Downloaded(ctx, c.ollamaAddress()); err != nil {
		m.Code = assistant.CodeOf(err)
	}
	return m
}

func (c *Config) ollamaAddress() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last.Assistant.Address
}

// Download gets a model of Ollama, and tells whether it could. Ollama resumes one
// that was interrupted.
func (c *Config) Download(ctx context.Context, model string) bool {
	c.percent.Store(0)
	defer c.percent.Store(0)
	return assistant.Pull(ctx, c.ollamaAddress(), strings.TrimSpace(model), func(done, total int64) {
		c.percent.Store(done * 100 / max(total, 1))
	}) == nil
}

// Progress returns the percentage of Download, 0 when unknown.
func (c *Config) Progress() int64 { return c.percent.Load() }

// CheckServer tells whether a Jellyfin server answers there.
func (c *Config) CheckServer(address string) bool {
	server, err := config.Server(address)
	return err == nil && server != "" && jellyfin.Reachable(context.Background(), server)
}

// PickProgram returns the path of a program, or "" if none was chosen.
func (c *Config) PickProgram(title string) string {
	path, err := application.Get().Dialog.OpenFile().SetTitle(title).AddFilter("*.exe", "*.exe").
		AttachToWindow(c.window).PromptForSingleSelection()
	if err != nil {
		return ""
	}
	return path
}

// PickFolder returns the path of a folder, or "" if none was chosen.
func (c *Config) PickFolder(title string) string {
	path, err := application.Get().Dialog.OpenFile().SetTitle(title).CanChooseDirectories(true).CanChooseFiles(false).
		AttachToWindow(c.window).PromptForSingleSelection()
	if err != nil {
		return ""
	}
	return path
}

// Reset puts a file that cannot be read aside, for the defaults to apply.
func (c *Config) Reset() (State, error) {
	aside := strings.TrimSuffix(c.path, ".json") + time.Now().Format("-20060102-150405") + ".json"
	err := os.Rename(c.path, aside)
	return c.State(), err
}

// Reasons why SetBoots refuses.
const (
	bootsNotInstalled = "not-installed"
	bootsNoRescue     = "no-rescue"
	bootsOtherShell   = "other-shell"
	bootsFailed       = "failed"
)

// SetBoots makes this account start on the launcher, or on the desktop, from its
// next logon. It returns why it cannot, or "".
func (*Config) SetBoots(on bool) string {
	change := shell.Uninstall
	if on {
		change = shell.Install
	}
	err := change(io.Discard)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, shell.ErrNotInstalled):
		return bootsNotInstalled
	case errors.Is(err, shell.ErrNoRescue):
		return bootsNoRescue
	case errors.Is(err, shell.ErrOtherShell):
		return bootsOtherShell
	}
	return bootsFailed
}

// Results of Uninstall.
const (
	uninstallDone    = "done"
	uninstallRefused = "refused"
	uninstallAccount = "account" // one still starts on the launcher
	uninstallFailed  = "failed"
)

// Uninstall removes the programs, after Windows has asked for the administrator
// rights. The settings of the account stay.
func (c *Config) Uninstall() string {
	if accounts, err := shell.Accounts(); err != nil || len(accounts) > 0 {
		return uninstallAccount
	}
	dir, err := programs.Dir()
	if err != nil {
		return uninstallFailed
	}
	code, err := elevate.Run(uintptr(c.window.NativeWindow()), filepath.Join(dir, programs.BridgeWindowless), "uninstall")
	switch {
	case errors.Is(err, elevate.ErrRefused):
		return uninstallRefused
	case err != nil:
		return uninstallFailed
	}
	switch reason := setup.Reason(code); {
	case reason == nil:
		return uninstallDone
	case errors.Is(reason, setup.ErrOtherAccount):
		return uninstallAccount
	}
	return uninstallFailed
}

// Close closes the window.
func (*Config) Close() { application.Get().Quit() }
