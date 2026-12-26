package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Launcher is a validated launcher configuration.
type Launcher struct {
	UI   UI    `json:"ui"`
	Apps []App `json:"apps"`
	// Startup lists what to run when the launcher replaces the desktop, which
	// would otherwise have started it.
	Startup  []Program `json:"startup"`
	Twitch   Twitch    `json:"twitch"`
	Jellyfin Jellyfin  `json:"jellyfin"`
}

// Jellyfin tells where the server is.
type Jellyfin struct {
	URL string `json:"url"`
	// Device is how Jellyfin's application names this PC, when that is not the
	// name of the PC.
	Device string `json:"device"`
}

// Twitch holds the settings of the built-in Twitch screen.
type Twitch struct {
	// ClientID identifies an application registered on dev.twitch.tv, instead of
	// the one built in. It is not a secret.
	ClientID string `json:"clientId"`
	Chat     bool   `json:"chat"` // show the chat when a stream opens
}

// ViewTwitch is the only built-in screen so far.
const ViewTwitch = "twitch"

// SourceJellyfin marks the application that plays what the server offers.
const SourceJellyfin = "jellyfin"

// Program is a program to start in the background.
type Program struct {
	Exe  string   `json:"exe"` // may contain %VARIABLES%
	Args []string `json:"args"`
}

// UI selects how the launcher looks and speaks. The frontend owns the lists of
// languages, themes and layouts, and falls back to its default for an unknown
// one, so that adding any of them never requires a change here.
type UI struct {
	Language string `json:"language"`
	Theme    string `json:"theme"`
	Layout   string `json:"layout"`
}

// App is an entry of the home screen: an external application, or a built-in
// screen when View is set.
type App struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Exe  string   `json:"exe"` // may contain %VARIABLES%
	Args []string `json:"args"`
	View string   `json:"view"`
	// Source is a service whose content the home screen shows for this
	// application, or empty.
	Source string `json:"source"`
	// Hidden applications are not on the home screen, but keep their settings.
	Hidden bool `json:"hidden,omitempty"`
	// Disposable applications have nothing to save, and are ended as soon as they
	// have no window. Set by the launcher for its own programs.
	Disposable bool   `json:"-"`
	Icon       string `json:"icon"` // a name known to the frontend, else the initial is shown
	Hue        int    `json:"hue"`  // 0-359; themes derive the actual colours from it
}

type launcherFile struct {
	Version int `json:"version"`
	Launcher
}

// DefaultLauncher returns the settings used when a field, or the file, is missing.
func DefaultLauncher() Launcher {
	return Launcher{
		UI: UI{Language: "fr", Theme: "velvet", Layout: "columns"},
		Apps: []App{
			{
				ID: "youtube", Name: "YouTube", Icon: "youtube", Hue: 25,
				Exe:  `%LOCALAPPDATA%\Programs\VacuumTube\VacuumTube.exe`,
				Args: []string{"--fullscreen"},
			},
			{
				ID: "jellyfin", Name: "Jellyfin", Icon: "jellyfin", Hue: 295,
				Exe:  `%ProgramFiles%\Jellyfin\Jellyfin Media Player\JellyfinMediaPlayer.exe`,
				Args: []string{"--tv", "--fullscreen"}, Source: SourceJellyfin,
			},
			{ID: "twitch", Name: "Twitch", Icon: "twitch", Hue: 325, View: ViewTwitch},
		},
	}
}

// LauncherPath returns where the file is expected.
func LauncherPath() (string, error) {
	roaming, err := os.UserConfigDir() // %APPDATA%
	return filepath.Join(roaming, "TiviLauncher", "launcher.json"), err
}

// LoadLauncher reads and validates the file at path.
func LoadLauncher(path string) (Launcher, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Launcher{}, err
	}
	l, err := ParseLauncher(data)
	if err != nil {
		return Launcher{}, fmt.Errorf("%s: %w", path, err)
	}
	return l, nil
}

// ParseLauncher validates a document. Missing "ui" fields keep their default;
// an "apps" list replaces the default one entirely.
func ParseLauncher(data []byte) (Launcher, error) {
	f := launcherFile{Launcher: DefaultLauncher()}
	defaults := f.Apps
	f.Apps = nil
	if err := decodeStrict(data, &f); err != nil {
		return Launcher{}, err
	}
	if err := checkVersion(f.Version); err != nil {
		return Launcher{}, err
	}
	if f.Apps == nil {
		f.Apps = defaults
	}
	return f.Launcher, f.validate()
}

// ValidClientID reports whether it can identify an application, or is empty.
func ValidClientID(id string) bool { return id == "" || clientID.MatchString(id) }

var clientID = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

var identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

func (l Launcher) validate() error {
	var errs []error
	for name, value := range map[string]string{
		"ui.language": l.UI.Language, "ui.theme": l.UI.Theme, "ui.layout": l.UI.Layout,
	} {
		if !identifier.MatchString(value) {
			errs = append(errs, fmt.Errorf("%s: %q is not a valid name", name, value))
		}
	}
	if !slices.ContainsFunc(l.Apps, func(a App) bool { return !a.Hidden }) {
		errs = append(errs, errors.New("apps: at least one must show"))
	}
	seen := make(map[string]bool)
	for i, app := range l.Apps {
		if !identifier.MatchString(app.ID) {
			errs = append(errs, fmt.Errorf("apps[%d]: invalid id %q", i, app.ID))
		}
		if seen[app.ID] {
			errs = append(errs, fmt.Errorf("apps[%d]: duplicate id %q", i, app.ID))
		}
		seen[app.ID] = true
		if app.Name == "" {
			errs = append(errs, fmt.Errorf("apps[%d]: name is required", i))
		}
		if (app.Exe == "") == (app.View == "") {
			errs = append(errs, fmt.Errorf("apps[%d]: either exe or view is required", i))
		}
		if app.View != "" && app.View != ViewTwitch {
			errs = append(errs, fmt.Errorf("apps[%d]: unknown view %q", i, app.View))
		}
		if app.Source != "" && (app.Source != SourceJellyfin || app.Exe == "") {
			errs = append(errs, fmt.Errorf("apps[%d]: unknown source %q, or no exe to play it", i, app.Source))
		}
		if app.Hue < 0 || app.Hue > 359 {
			errs = append(errs, fmt.Errorf("apps[%d]: hue %d is outside 0-359", i, app.Hue))
		}
	}
	for i, program := range l.Startup {
		if program.Exe == "" {
			errs = append(errs, fmt.Errorf("startup[%d]: exe is required", i))
		}
	}
	if !ValidClientID(l.Twitch.ClientID) {
		errs = append(errs, errors.New("twitch.clientId: expected letters and digits only"))
	}
	if l.Jellyfin.URL != "" {
		if err := checkServer(l.Jellyfin.URL); err != nil {
			errs = append(errs, fmt.Errorf("jellyfin.url: %w", err))
		}
	}
	return errors.Join(errs...)
}

// isLocal reports whether a host can only be on the local network.
func isLocal(host string) bool {
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".local")
}

// checkServer refuses to send a session in clear over the Internet.
func checkServer(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("expected an address such as https://tv.example.com")
	}
	if u.Scheme == "https" || (u.Scheme == "http" && isLocal(u.Hostname())) {
		return nil
	}
	return errors.New("https is required outside the local network")
}
