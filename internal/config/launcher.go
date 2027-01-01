package config

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"tivilauncher/internal/browser"
	"tivilauncher/internal/fart"
	"tivilauncher/internal/gibbon"
	"tivilauncher/internal/module"
	"tivilauncher/internal/modules"
	"tivilauncher/internal/scream"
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
	// Assistant answers questions.
	Assistant Assistant `json:"assistant"`
	Phone     Phone     `json:"phone"`
	// Left out when empty, like all that follows: older versions do not know them.
	News    News    `json:"news,omitzero"`
	Browser Browser `json:"browser,omitzero"`
	Photos  Photos  `json:"photos,omitzero"`
	Radio   Radio   `json:"radio,omitzero"`
	Cast    Cast    `json:"cast,omitzero"`
	// AutoUpdate installs new versions without asking, when nobody uses the TV.
	AutoUpdate bool `json:"autoUpdate,omitempty"`
	// ShortcutsOff leaves the keys and the buttons of internal/shortcuts to Windows.
	ShortcutsOff bool `json:"shortcutsOff,omitempty"`
	// RemoteNoise is how loud the presses on a remote are, as in internal/fart. Empty for
	// the default.
	RemoteNoise string `json:"remoteNoise,omitempty"`
	// Gibbon is how often one sings, as in internal/gibbon. Empty for the default.
	Gibbon string `json:"gibbon,omitempty"`
	// Scream is how often a monster jumps at the user, as in internal/scream. Empty for never.
	Scream string `json:"scream,omitempty"`
	// Modules are the sections of internal/modules, by ID. In the file, they are next
	// to the others.
	Modules map[string]module.Settings `json:"-"`
}

// Noise is RemoteNoise, or its default.
func (l Launcher) Noise() string { return cmp.Or(l.RemoteNoise, fart.Normal) }

// GibbonOften is Gibbon, or its default.
func (l Launcher) GibbonOften() string { return cmp.Or(l.Gibbon, gibbon.Sometimes) }

// ScreamOften is Scream, or its default: nobody gets a fright without asking for it.
func (l Launcher) ScreamOften() string { return cmp.Or(l.Scream, scream.Off) }

// SetModule changes the settings of a module. Copies of l keep theirs.
func (l *Launcher) SetModule(id string, settings module.Settings) {
	l.Modules = maps.Clone(l.Modules)
	l.Modules[id] = settings
}

// Photos tells where the photos of the TV are.
type Photos struct {
	// Folders are read and never written. A share of the network is one too.
	Folders []string `json:"folders,omitempty"`
}

const maxPhotoFolders = 16

// News tells what to read.
type News struct {
	// Sources are identifiers of the built-in list of internal/news. Nil means those
	// chosen by default, and an empty list none.
	Sources *[]string `json:"sources,omitempty"`
	Feeds   []Feed    `json:"feeds,omitempty"` // added by the user
}

// Feed is an RSS or Atom feed added by the user.
type Feed struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Off  bool   `json:"off,omitempty"`
	// Local: on the home network, which the other feeds may not reach.
	Local bool `json:"local,omitempty"`
}

// Cast lets phones and computers show their screen on the TV.
type Cast struct {
	AirPlay  bool `json:"airplay,omitempty"` // from Apple
	Miracast bool `json:"miracast,omitempty"`
	// Open receivers let any device in without a code.
	AirPlayOpen  bool `json:"airplayOpen,omitempty"`
	MiracastOpen bool `json:"miracastOpen,omitempty"`
	// AirPlayCard is the only network card where AirPlay shows, empty for all of them.
	AirPlayCard string `json:"airplayCard,omitempty"`
}

// Radio holds the settings of the Internet radio.
type Radio struct {
	Stations []RadioStation `json:"stations,omitempty"` // added to the built-in ones
}

// RadioStation is a stream added by the user.
type RadioStation struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Browser holds the settings of the browser of the TV.
type Browser struct {
	// ShowAds turns the blocker of advertisements off everywhere.
	ShowAds bool `json:"showAds,omitempty"`
	// Allowed are the hosts where it is off.
	Allowed []string `json:"allowed,omitempty"`
	// Search is the engine that looks for what is not an address, empty for the
	// default one.
	Search string `json:"search,omitempty"`
	// ShowCookies leaves the banners about cookies. Left out when false: older versions
	// do not know it.
	ShowCookies bool `json:"showCookies,omitempty"`
}

// Phone lets phones of the local network be a remote.
type Phone struct {
	Enabled bool `json:"enabled"`
	// Card is the network card to use, empty for the one of the default route.
	// Left out when empty: version 1.3.0 does not know it.
	Card string `json:"card,omitempty"`
}

// Engines of the assistant.
const (
	EngineOllama = "ollama" // a model on this PC, or on another one at home
	EngineClaude = "claude" // over the Internet, with the key of the user
	EngineGroq   = "groq"   // the same, free up to a number of requests a day
)

// Assistant tells what answers the questions. The keys of Claude and Groq are
// not here: they are kept encrypted, in files of their own.
type Assistant struct {
	Engine      string `json:"engine"`
	Address     string `json:"address"`     // of Ollama, when it is not on this PC
	Model       string `json:"model"`       // of Ollama, instead of the default one
	ClaudeModel string `json:"claudeModel"` // the same for Claude
	// GroqModel is the same for Groq. Left out when empty: older versions do not know it.
	GroqModel string `json:"groqModel,omitempty"`
	// Voice reads the answers aloud: a name of speech.Voices, "off", or empty for
	// the default one. Left out when empty: older versions do not know it.
	Voice string `json:"voice,omitempty"`
	// Recognition is the model that hears the user: one of the constants below, or
	// empty for the automatic choice. Left out when empty as well.
	Recognition string `json:"recognition,omitempty"`
}

// What Assistant.Recognition can be.
const (
	RecognitionAuto     = "auto" // according to the PC
	RecognitionFast     = "fast"
	RecognitionAccurate = "accurate"
)

func (a Assistant) validate() error {
	if a.Engine != EngineOllama && a.Engine != EngineClaude && a.Engine != EngineGroq {
		return fmt.Errorf("assistant.engine: unknown engine %q", a.Engine)
	}
	for _, name := range []string{a.Model, a.ClaudeModel, a.GroqModel} {
		if name != "" && !modelName.MatchString(name) {
			return fmt.Errorf("assistant: %q is not the name of a model", name)
		}
	}
	if a.Voice != "" && !identifier.MatchString(a.Voice) {
		return fmt.Errorf("assistant.voice: %q is not a valid name", a.Voice)
	}
	switch a.Recognition {
	case "", RecognitionAuto, RecognitionFast, RecognitionAccurate:
	default:
		return fmt.Errorf("assistant.recognition: unknown choice %q", a.Recognition)
	}
	return nil
}

var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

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
	// Language is that of the channels to discover, or LanguageAll.
	Language string `json:"language"`
	// Grouped shows one card for all the streams that play, in the open applications,
	// rather than one each. Left out when false: older versions do not know it.
	Grouped bool `json:"grouped,omitempty"`
}

// LanguageAll shows the channels to discover whatever their language.
const LanguageAll = "all"

var streamLanguage = regexp.MustCompile(`^([a-z]{2}|all)$`)

// Built-in screens that an application can stand for.
const (
	ViewTwitch    = "twitch"
	ViewAssistant = "assistant"
	ViewBrowser   = "browser"
	ViewNews      = "news"
	ViewPhotos    = "photos"
	ViewRadio     = "radio"
	ViewAirPlay   = "airplay"
	ViewMiracast  = "miracast"
)

var views = append([]string{ViewTwitch, ViewAssistant, ViewBrowser, ViewNews, ViewPhotos, ViewRadio, ViewAirPlay, ViewMiracast}, modules.IDs()...)

// newViews came after people had saved their list of applications.
var newViews = append([]string{ViewAssistant, ViewBrowser, ViewNews, ViewPhotos, ViewRadio, ViewAirPlay, ViewMiracast}, modules.IDs()...)

// addNewApps puts Steam and the built-in screens that a saved list does not know about
// at its end. Those that nobody wants are hidden, not removed.
func addNewApps(list []App) []App {
	for _, app := range DefaultLauncher().Apps {
		known := func(a App) bool {
			return a.ID == app.ID || app.View != "" && a.View == app.View || app.Steam() && a.Steam() ||
				app.URL != "" && a.URL != "" && browser.Host(a.URL) == browser.Host(app.URL)
		}
		if (app.Steam() || app.URL != "" || slices.Contains(newViews, app.View)) && !slices.ContainsFunc(list, known) {
			list = append(list, app)
		}
	}
	return list
}

// Services whose content an application plays.
const (
	SourceJellyfin = "jellyfin"
	SourceYouTube  = "youtube" // only VacuumTube, for its --deeplink option
)

var sources = []string{SourceJellyfin, SourceYouTube}

// addNewSources completes a list saved before YouTube had any content.
func addNewSources(list []App) {
	for i, app := range list {
		if app.ID == SourceYouTube && app.Source == "" && strings.HasSuffix(strings.ToLower(app.Exe), `\vacuumtube.exe`) {
			list[i].Source = SourceYouTube
		}
	}
}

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
	Keyboard string `json:"keyboard"` // arrangement of the letters on the TV
	// Saver protects an OLED screen when nothing is pressed for SaverDelay
	// minutes. Empty and zero are the defaults of the frontend, and are left out
	// of the file, which older versions can then still read.
	Saver      string `json:"saver,omitempty"`
	SaverDelay int    `json:"saverDelay,omitempty"`
	// Motion says whether the pages move, whatever Windows asks. Empty follows
	// Windows, and is left out of the file for the same reason.
	Motion string `json:"motion,omitempty"`
	// Highlight is how much what has the focus stands out, empty for the default.
	Highlight string `json:"highlight,omitempty"`
	// Scale is how large everything is drawn, in percent. 0 is the usual size.
	Scale int `json:"scale,omitempty"`
	// Transparency is how much what is behind the small pictures shows through them, in
	// percent. 0 is opaque.
	Transparency int `json:"transparency,omitempty"`
	// DiscoverOff are the rows that the first page leaves out, with commas between.
	// Not those it shows: a later version may have more.
	DiscoverOff string `json:"discoverOff,omitempty"`
	// WeatherOff is the same for what the home screen tells of the weather.
	WeatherOff string `json:"weatherOff,omitempty"`
	// Evening shows a darker theme and less light between two hours. The other
	// ones are empty for the defaults of the frontend. From may be "sunset".
	Evening      bool   `json:"evening,omitempty"`
	EveningFrom  string `json:"eveningFrom,omitempty"`
	EveningUntil string `json:"eveningUntil,omitempty"`
	EveningTheme string `json:"eveningTheme,omitempty"`
}

// Smaller cannot be read, and larger does not fit.
const minScale, maxScale = 50, 200

// Beyond this, a small picture cannot be made out.
const maxTransparency = 80

// The longest wait before the screen is protected.
const maxSaverDelay = 30

// App is an entry of the home screen: an external application, a built-in screen
// when View is set, or a site when URL is.
type App struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Exe  string   `json:"exe"` // may contain %VARIABLES%
	Args []string `json:"args"`
	View string   `json:"view"`
	// URL is a site pinned to the home screen, that the browser of the TV opens.
	URL string `json:"url,omitempty"`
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

// Steam reports whether the application is Steam, which internal/apps handles apart.
func (a App) Steam() bool {
	exe := strings.ToLower(a.Exe)
	return exe == "steam.exe" || strings.HasSuffix(exe, `\steam.exe`)
}

type launcherFile struct {
	Version int `json:"version"`
	Launcher
}

// DefaultLauncher returns the settings used when a field, or the file, is missing.
func DefaultLauncher() Launcher {
	l := Launcher{
		UI: UI{Language: "fr", Theme: "velvet", Layout: "columns", Keyboard: "azerty"},
		Apps: []App{
			{
				ID: "youtube", Name: "YouTube", Icon: "youtube", Hue: 25,
				Exe: `%LOCALAPPDATA%\Programs\VacuumTube\VacuumTube.exe`,
				// The second one keeps the video drawn while something covers it.
				Args: []string{"--fullscreen", "--disable-features=CalculateNativeWinOcclusion"}, Source: SourceYouTube,
			},
			{
				ID: "jellyfin", Name: "Jellyfin", Icon: "jellyfin", Hue: 295,
				Exe:  `%ProgramFiles%\Jellyfin\Jellyfin Media Player\JellyfinMediaPlayer.exe`,
				Args: []string{"--tv", "--fullscreen"}, Source: SourceJellyfin,
			},
			{ID: "twitch", Name: "Twitch", Icon: "twitch", Hue: 325, View: ViewTwitch},
			{
				ID: "steam", Name: "Steam", Icon: "steam", Hue: 215,
				Exe: `%ProgramFiles(x86)%\Steam\steam.exe`,
				// The first one when Steam starts, the second one when it runs already.
				Args: []string{"-bigpicture", "steam://open/bigpicture"},
			},
		},
		Twitch:    Twitch{Language: "fr"},
		Assistant: Assistant{Engine: EngineOllama},
		Modules:   make(map[string]module.Settings),
	}
	for _, m := range modules.All {
		l.Apps = append(l.Apps, App{ID: m.ID, Name: m.Name, Icon: m.ID, Hue: m.Hue, View: m.ID})
		l.Modules[m.ID] = m.Settings()
	}
	l.Apps = append(l.Apps,
		App{ID: "assistant", Name: "Assistant", Icon: "assistant", Hue: 165, View: ViewAssistant},
		App{ID: "news", Name: "Actualités", Icon: "news", Hue: 100, View: ViewNews},
		App{ID: "browser", Name: "Navigateur", Icon: "browser", Hue: 200, View: ViewBrowser},
		App{ID: "photos", Name: "Photos", Icon: "photos", Hue: 60, View: ViewPhotos},
		App{ID: "radio", Name: "Radio", Icon: "radio", Hue: 50, View: ViewRadio},
		App{ID: "airplay", Name: "AirPlay", Icon: "airplay", Hue: 250, View: ViewAirPlay},
		App{ID: "miracast", Name: "Miracast", Icon: "cast", Hue: 190, View: ViewMiracast},
		App{ID: "tiktok", Name: "TikTok", Icon: "tiktok", Hue: 350, URL: "https://www.tiktok.com/foryou"},
		App{ID: "instagram", Name: "Instagram", Icon: "instagram", Hue: 340, URL: "https://www.instagram.com/reels/"},
	)
	return l
}

// BuiltInSite tells whether an application is a site that comes with the launcher: a list
// without it would get it again.
func BuiltInSite(a App) bool {
	return a.URL != "" && slices.ContainsFunc(DefaultLauncher().Apps, func(b App) bool { return b.ID == a.ID && b.URL != "" })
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
	l.Apps = addNewApps(l.Apps)
	addNewSources(l.Apps)
	return l, nil
}

// ParseLauncher validates a document. Missing "ui" fields keep their default;
// an "apps" list replaces the default one entirely.
func ParseLauncher(data []byte) (Launcher, error) {
	f := launcherFile{Launcher: DefaultLauncher()}
	defaults := f.Apps
	f.Apps = nil
	data, err := readModules(data, f.Modules)
	if err != nil {
		return Launcher{}, err
	}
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

// readModules fills the sections of the modules, and returns the rest of the
// document: a struct cannot have fields that depend on a list.
func readModules(data []byte, into map[string]module.Settings) ([]byte, error) {
	var sections map[string]json.RawMessage
	if err := decodeStrict(data, &sections); err != nil {
		return nil, err
	}
	for name, section := range sections {
		settings, ok := into[strings.ToLower(name)]
		if !ok {
			continue
		}
		if err := decodeStrict(section, settings); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		delete(sections, name)
	}
	return json.Marshal(sections)
}

// ValidClientID reports whether it can identify an application, or is empty.
func ValidClientID(id string) bool { return id == "" || clientID.MatchString(id) }

var clientID = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

// An hour of the day, or nothing.
var hour = regexp.MustCompile(`^(([01][0-9]|2[0-3]):[0-5][0-9])?$`)

// Names with commas between, or nothing.
var identifiers = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,31}(,[a-z0-9][a-z0-9-]{0,31}){0,31})?$`)

var identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

func (l Launcher) validate() error {
	var errs []error
	for name, value := range map[string]string{
		"ui.language": l.UI.Language, "ui.theme": l.UI.Theme, "ui.layout": l.UI.Layout, "ui.keyboard": l.UI.Keyboard,
	} {
		if !identifier.MatchString(value) {
			errs = append(errs, fmt.Errorf("%s: %q is not a valid name", name, value))
		}
	}
	if l.UI.Saver != "" && !identifier.MatchString(l.UI.Saver) {
		errs = append(errs, fmt.Errorf("ui.saver: %q is not a valid name", l.UI.Saver))
	}
	if l.UI.Motion != "" && !identifier.MatchString(l.UI.Motion) {
		errs = append(errs, fmt.Errorf("ui.motion: %q is not a valid name", l.UI.Motion))
	}
	if l.UI.Highlight != "" && !identifier.MatchString(l.UI.Highlight) {
		errs = append(errs, fmt.Errorf("ui.highlight: %q is not a valid name", l.UI.Highlight))
	}
	if l.UI.Scale != 0 && (l.UI.Scale < minScale || l.UI.Scale > maxScale) {
		errs = append(errs, fmt.Errorf("ui.scale: %d is outside %d-%d percent", l.UI.Scale, minScale, maxScale))
	}
	if l.UI.Transparency < 0 || l.UI.Transparency > maxTransparency {
		errs = append(errs, fmt.Errorf("ui.transparency: %d is outside 0-%d percent", l.UI.Transparency, maxTransparency))
	}
	if !identifiers.MatchString(l.UI.DiscoverOff) {
		errs = append(errs, fmt.Errorf("ui.discoverOff: %q is not a list of names", l.UI.DiscoverOff))
	}
	if !identifiers.MatchString(l.UI.WeatherOff) {
		errs = append(errs, fmt.Errorf("ui.weatherOff: %q is not a list of names", l.UI.WeatherOff))
	}
	if l.UI.SaverDelay < 0 || l.UI.SaverDelay > maxSaverDelay {
		errs = append(errs, fmt.Errorf("ui.saverDelay: %d is outside 0-%d minutes", l.UI.SaverDelay, maxSaverDelay))
	}
	if l.UI.EveningFrom != "sunset" && !hour.MatchString(l.UI.EveningFrom) {
		errs = append(errs, fmt.Errorf("ui.eveningFrom: %q is not an hour, nor sunset", l.UI.EveningFrom))
	}
	if !hour.MatchString(l.UI.EveningUntil) {
		errs = append(errs, fmt.Errorf("ui.eveningUntil: %q is not an hour", l.UI.EveningUntil))
	}
	if l.UI.EveningTheme != "" && !identifier.MatchString(l.UI.EveningTheme) {
		errs = append(errs, fmt.Errorf("ui.eveningTheme: %q is not a valid name", l.UI.EveningTheme))
	}
	if !fart.Valid(l.Noise()) {
		errs = append(errs, fmt.Errorf("remoteNoise: unknown choice %q", l.RemoteNoise))
	}
	if !gibbon.Valid(l.GibbonOften()) {
		errs = append(errs, fmt.Errorf("gibbon: unknown choice %q", l.Gibbon))
	}
	if !scream.Valid(l.ScreamOften()) {
		errs = append(errs, fmt.Errorf("scream: unknown choice %q", l.Scream))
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
		if ways := countSet(app.Exe, app.View, app.URL); ways != 1 {
			errs = append(errs, fmt.Errorf("apps[%d]: one of exe, view and url is required", i))
		}
		if app.URL != "" && !ValidSite(app.URL) {
			errs = append(errs, fmt.Errorf("apps[%d]: %q is not the address of a site", i, app.URL))
		}
		if app.View != "" && !slices.Contains(views, app.View) {
			errs = append(errs, fmt.Errorf("apps[%d]: unknown view %q", i, app.View))
		}
		if app.Source != "" && (!slices.Contains(sources, app.Source) || app.Exe == "") {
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
	if !streamLanguage.MatchString(l.Twitch.Language) {
		errs = append(errs, fmt.Errorf("twitch.language: expected two letters, or %q", LanguageAll))
	}
	for i, feed := range l.News.Feeds {
		if feed.Name == "" || !ValidSite(feed.URL) {
			errs = append(errs, fmt.Errorf("news.feeds[%d]: expected a name and an address", i))
		}
	}
	if len(l.Photos.Folders) > maxPhotoFolders {
		errs = append(errs, fmt.Errorf("photos.folders: at most %d", maxPhotoFolders))
	}
	for i, folder := range l.Photos.Folders {
		if !filepath.IsAbs(folder) {
			errs = append(errs, fmt.Errorf("photos.folders[%d]: %q is not the whole path of a folder", i, folder))
		}
	}
	for i, station := range l.Radio.Stations {
		if station.Name == "" || !ValidSite(station.URL) {
			errs = append(errs, fmt.Errorf("radio.stations[%d]: expected a name and an address", i))
		}
	}
	if err := l.Assistant.validate(); err != nil {
		errs = append(errs, err)
	}
	for id, settings := range l.Modules {
		if err := settings.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("%s.%w", id, err))
		}
	}
	if l.Jellyfin.URL != "" {
		if err := checkServer(l.Jellyfin.URL); err != nil {
			errs = append(errs, fmt.Errorf("jellyfin.url: %w", err))
		}
	}
	return errors.Join(errs...)
}

func countSet(values ...string) (n int) {
	for _, v := range values {
		if v != "" {
			n++
		}
	}
	return n
}

// ValidSite reports whether an address is one that the browser of the TV may open.
func ValidSite(address string) bool {
	u, err := url.Parse(address)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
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
