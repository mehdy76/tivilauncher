package main

import (
	"context"
	"errors"
	"io/fs"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tivilauncher/internal/config"
	"tivilauncher/internal/jellyfin"
	"tivilauncher/internal/preferences"
	"tivilauncher/internal/qbittorrent"
	"tivilauncher/internal/secret"
	"tivilauncher/internal/twitch"
	"tivilauncher/internal/update"
	"tivilauncher/internal/youtube"
)

// Config is what the page can do.
type Config struct {
	path    string
	secrets preferences.Secrets // the keys of the assistant and the identifier for YouTube, never given to the page
	// torrents is the account of qBittorrent, the same.
	torrents secret.File
	window   *application.WebviewWindow
	download preferences.Download

	mu   sync.Mutex           // held while the file is read or written
	last preferences.Settings // what the page and the file last agreed on
}

// State is everything that the page shows.
type State struct {
	Settings preferences.Settings `json:"settings"`
	Broken   bool                 `json:"broken"` // the file cannot be read, these are the defaults
	Missing  []string             `json:"missing"`
	Version  string               `json:"version"`
	// BuiltInTwitch tells that no identifier is needed.
	BuiltInTwitch bool `json:"builtInTwitch"`
	Installed     bool `json:"installed"`
	Boots         bool `json:"boots"` // this account starts on the launcher
	// Keys tells which engines have a key.
	Keys    map[string]bool `json:"keys"`
	YouTube bool            `json:"youtube"` // an identifier is kept
	// BuiltInYouTube tells that one is not needed.
	BuiltInYouTube bool `json:"builtInYouTube"`
	// QBittorrent is not in Settings: it is only kept if it works.
	QBittorrent QBittorrent `json:"qbittorrent"`
}

// QBittorrent is the server whose downloads the TV shows.
type QBittorrent struct {
	URL  string `json:"url"`  // empty when there is none
	User string `json:"user"` // empty when none is needed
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
	settings := preferences.From(l)
	c.last = settings
	return State{
		Settings: settings, Broken: broken, Missing: preferences.Missing(settings), Version: update.Version,
		BuiltInTwitch: twitch.BuiltInClientID != "", Installed: preferences.Installed(), Boots: preferences.Boots(),
		Keys: c.secrets.Keys(), YouTube: c.secrets.YouTube(), BuiltInYouTube: youtube.BuiltIn().Valid(),
		QBittorrent: c.qBittorrent(l),
	}
}

// Saved is the result of Save.
type Saved struct {
	Refused string   `json:"refused"` // a field, empty when everything is saved
	Missing []string `json:"missing"`
}

// Save writes the settings, or nothing if one is refused.
func (c *Config) Save(s preferences.Settings) Saved {
	c.mu.Lock()
	defer c.mu.Unlock()
	refused := preferences.Save(c.path, c.last, s)
	if refused == "" {
		c.last = s
	}
	return Saved{Refused: refused, Missing: preferences.Missing(s)}
}

// SaveKey keeps the key of the user for an engine. It returns why it cannot, or "".
func (c *Config) SaveKey(engine, key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.secrets.SaveKey(engine, key)
}

// ForgetKey deletes it, and tells whether it is gone.
func (c *Config) ForgetKey(engine string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.secrets.ForgetKey(engine)
}

// SaveYouTube keeps the identifier that the user made on Google Cloud. It returns why
// it cannot, or "".
func (c *Config) SaveYouTube(clientID, clientSecret string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.secrets.SaveYouTube(clientID, clientSecret)
}

// ForgetYouTube deletes it, and tells whether it is gone.
func (c *Config) ForgetYouTube() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.secrets.ForgetYouTube()
}

func (c *Config) qBittorrent(l config.Launcher) QBittorrent {
	saved, ok := l.Modules[qbittorrent.ID].(*qbittorrent.Settings)
	if !ok || saved.URL == "" {
		return QBittorrent{}
	}
	return QBittorrent{URL: saved.URL, User: qbittorrent.User(c.torrents, saved.URL)}
}

// ConnectQBittorrent keeps an account that works, with the password that was kept
// when keep is set. It returns why it cannot, or "".
func (c *Config) ConnectQBittorrent(url, user, password string, keep bool) string {
	login := qbittorrent.Login{URL: url, User: user, Password: &password}
	if keep {
		login.Password = nil
	}
	return qbittorrent.Connect(context.Background(), c.torrents, login, c.setQBittorrent)
}

// ForgetQBittorrent deletes the account and the address, and tells whether they are
// gone.
func (c *Config) ForgetQBittorrent() bool {
	return c.torrents.Delete() == nil && c.setQBittorrent("") == nil
}

// setQBittorrent writes the address if it is another one: the launcher starts again
// when its file changes, and reads the account again by itself.
func (c *Config) setQBittorrent(address string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, err := config.LoadLauncher(c.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if c.qBittorrent(l).URL == address {
		return nil
	}
	return config.EditLauncher(c.path, func(l *config.Launcher) error {
		l.SetModule(qbittorrent.ID, &qbittorrent.Settings{URL: address})
		return nil
	})
}

// Models asks Ollama for its own, and starts it if needed.
func (c *Config) Models(ctx context.Context) preferences.Models {
	return preferences.ListModels(ctx, c.ollamaAddress())
}

func (c *Config) ollamaAddress() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.last.Assistant.Address
}

// Download gets a model of Ollama, and tells whether it could.
func (c *Config) Download(ctx context.Context, model string) bool {
	return c.download.Run(ctx, c.ollamaAddress(), model)
}

// Progress returns the percentage of Download, 0 when unknown.
func (c *Config) Progress() int64 { return c.download.Progress() }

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
	err := preferences.Reset(c.path)
	return c.State(), err
}

// SetBoots makes this account start on the launcher, or on the desktop, from its
// next logon. It returns why it cannot, or "".
func (*Config) SetBoots(on bool) string { return preferences.SetBoots(on) }

// Uninstall removes the programs, after Windows has asked for the administrator
// rights. The settings of the account stay.
func (c *Config) Uninstall() string { return preferences.Uninstall(uintptr(c.window.NativeWindow())) }

// Close closes the window.
func (*Config) Close() { application.Get().Quit() }
