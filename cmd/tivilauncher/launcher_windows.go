package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/assistant"
	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/browser"
	"tivilauncher/internal/config"
	"tivilauncher/internal/connections"
	"tivilauncher/internal/fart"
	"tivilauncher/internal/gibbon"
	"tivilauncher/internal/jellyfin"
	"tivilauncher/internal/media"
	"tivilauncher/internal/netstate"
	"tivilauncher/internal/news"
	"tivilauncher/internal/noise"
	"tivilauncher/internal/phone"
	"tivilauncher/internal/photos"
	"tivilauncher/internal/power"
	"tivilauncher/internal/preferences"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/radio"
	"tivilauncher/internal/scream"
	"tivilauncher/internal/screentime"
	"tivilauncher/internal/secret"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/sleeptimer"
	"tivilauncher/internal/source"
	"tivilauncher/internal/speech"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/stats"
	"tivilauncher/internal/twitch"
	"tivilauncher/internal/update"
	"tivilauncher/internal/voice"
	"tivilauncher/internal/volumebar"
	"tivilauncher/internal/youtube"
)

const (
	healthInterval = 2 * time.Second
	pauseTimeout   = 3 * time.Second
	itemsDelay     = 4 * time.Second
	// startGrace hides alerts while Windows is still starting the bridge and
	// connecting to the network.
	startGrace = 30 * time.Second
)

// AppView is an application as the frontend sees it.
type AppView struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Icon   string      `json:"icon"`
	Image  string      `json:"image"` // of a site, as a data: address
	Hue    int         `json:"hue"`
	View   string      `json:"view"`
	URL    string      `json:"url"` // of a pinned site
	Source string      `json:"source"`
	Status apps.Status `json:"status"`
	Reason apps.Reason `json:"reason"`
}

// Snapshot is everything the home screen shows. It is mirrored in
// frontend/src/types.ts.
type Snapshot struct {
	UI          config.UI `json:"ui"`
	Apps        []AppView `json:"apps"`
	Online      bool      `json:"online"`
	Bridge      bool      `json:"bridge"`
	ConfigError bool      `json:"configError"`
	Menu        Menu      `json:"menu"`
	// Revision grows, for the page to ignore a snapshot that arrives late.
	Revision uint64 `json:"revision"`
	// Screen is the built-in screen shown, empty for the home screen.
	Screen      string                       `json:"screen"`
	Twitch      TwitchView                   `json:"twitch"`
	Jellyfin    source.State[jellyfin.Items] `json:"jellyfin"`
	YouTube     source.State[youtube.Items]  `json:"youtube"`
	Assistant   assistant.State              `json:"assistant"`
	Voice       VoiceView                    `json:"voice"`
	Settings    Settings                     `json:"settings"`
	Update      update.State                 `json:"update"`
	Phone       phone.State                  `json:"phone"`
	Stage       StageView                    `json:"stage"`
	News        news.State                   `json:"news"`
	Photos      photos.State                 `json:"photos"`
	Browser     browser.State                `json:"browser"`
	Radio       radio.State                  `json:"radio"`
	Connections connections.State            `json:"connections"`
	// Modules are the states of internal/modules, by ID.
	Modules map[string]any `json:"modules"`
	// Reading: an answer is being read aloud.
	Reading bool             `json:"reading,omitempty"`
	Sleep   sleeptimer.State `json:"sleep"` // the sleep timer
	// Device is what was used last: see device_windows.go.
	Device string `json:"device"`
	// Video is the file of the PC that plays, or null.
	Video *VideoView `json:"video"`
	// VideoEngine is about the download of what reads the videos.
	VideoEngine EngineState `json:"videoEngine"`
	// Cast receives the screens of phones and computers.
	Cast CastView `json:"cast"`
	// Noise is the one that the user asked for.
	Noise NoiseView `json:"noise"`
}

// Settings are those that the settings screen shows, besides UI.
type Settings struct {
	Chat    bool     `json:"chat"`
	Streams string   `json:"streams"`     // language of the Twitch channels to discover
	Cards   string   `json:"streamCards"` // of the streams that play: "each" or "one"
	Engine  string   `json:"engine"`      // of the assistant
	Models  []string `json:"models"`      // of that engine, null when unknown; the one in use is in Assistant
	Voices  []string `json:"voices"`      // that can read its answers, null when none is installed
	Voice   string   `json:"voice"`       // the one in use, "off" for none
	// Recognitions are the choices of the model that hears the user, null when
	// there is only one.
	Recognitions []string     `json:"recognitions"`
	Recognition  string       `json:"recognition"`
	AutoUpdate   bool         `json:"autoUpdate"`
	Shortcuts    bool         `json:"shortcuts"`   // see internal/shortcuts
	RemoteNoise  string       `json:"remoteNoise"` // see internal/fart
	Gibbon       string       `json:"gibbon"`      // see internal/gibbon
	Scream       string       `json:"scream"`      // see internal/scream
	Unsaved      bool         `json:"unsaved"`     // the last change will be lost on exit
	Server       string       `json:"server"`      // of Jellyfin
	Apps         []AppSetting `json:"apps"`
}

// AppSetting tells whether an application is on the home screen.
type AppSetting struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Hidden    bool   `json:"hidden"`
	Installed bool   `json:"installed"`
}

// Built-in screens.
const (
	screenHome      = ""
	screenTwitch    = config.ViewTwitch
	screenJellyfin  = config.SourceJellyfin
	screenYouTube   = config.SourceYouTube
	screenSettings  = "settings"
	screenServer    = "server"
	screenAssistant = config.ViewAssistant
	screenPhone     = "phone"
	screenNews      = config.ViewNews
	screenFeeds     = "feeds" // chooses the sources of the news
	screenRadio     = config.ViewRadio
	screenBrowser   = config.ViewBrowser
	screenPhotos    = config.ViewPhotos
	screenAirPlay   = config.ViewAirPlay
	screenMiracast  = config.ViewMiracast
	screenStats     = "stats" // what the PC is doing
	screenWiFi      = connections.ScreenWiFi
	screenEthernet  = connections.ScreenEthernet
	screenBluetooth = connections.ScreenBluetooth
)

// TwitchView is what the Twitch screen shows.
type TwitchView struct {
	source.State[[]twitch.Stream]
	Player Player `json:"player"`
	// Adding: a channel is being chosen for the player, in the corner meanwhile.
	Adding bool `json:"adding"`
	// Replacing: while adding, it takes the place of what plays, that nothing can go next to.
	Replacing bool `json:"replacing"`
	// Leaving: Back was pressed in the player. It goes on, and Back again closes it.
	Leaving bool `json:"leaving"`
}

// Player is the state of the window that plays a stream.
type Player struct {
	Channel string      `json:"channel"`
	Status  apps.Status `json:"status"`
	Reason  apps.Reason `json:"reason"`
}

// Menu is the Power menu.
type Menu struct {
	Open   bool `json:"open"`
	Failed bool `json:"failed"` // Windows refused the last choice
	// Black: instead of the menu, nothing at all until the next press.
	Black bool `json:"black"`
}

// Launcher is the only service exposed to the frontend. Its exported methods
// are callable from the page, so it must never be bound to a window that shows
// third-party content.
type Launcher struct {
	cfg         config.Launcher // UI, Apps and Twitch.Chat change, under mu
	configPath  string
	configError bool
	shownTheme  string          // by the page, for phones; under mu
	game        json.RawMessage // that the page plays, for phones; under mu
	log         *slog.Logger
	apps        *apps.Manager
	twitch      *twitch.Service
	jellyfin    *jellyfin.Service
	youtube     *youtube.Service
	youtubeFile string // of its identifier
	modules     []running
	news        *news.Service
	photos      *photos.Library
	radio       *radio.Radio
	connections *connections.Service
	assistant   *assistant.Session
	dataDir     string
	noise       noiseMaker
	noiseClient *http.Client // for the pictures of the noises
	soundNoise  func(wav []byte)
	// writeRecipe asks Groq how a noise sounds.
	writeRecipe  func(ctx context.Context, model, question string) ([]byte, error)
	media        assistant.Memory // of what was played and found
	names        spokenNames
	speechDir    string
	voices       []string // that can read the answers, when the launcher started
	recognitions []string // models that hear the user, likewise
	// listModels asks Ollama for its models. It is nil in the tests, for them not to
	// start it. models is what the settings screen offers.
	listModels   func(ctx context.Context, address string) ([]string, error)
	models       []string
	voice        *voice.Service
	update       *update.Service
	phone        *phone.Service
	phoneMu      sync.Mutex // held while the firewall opens
	openFirewall func() error
	padAt        atomic.Int64 // when a controller was last used
	typed        atomic.Bool  // the last key came from a keyboard, rather than from the remote
	alive        atomic.Bool  // the page gave a sign of life
	usable       sync.Once
	emit         func(Snapshot)
	showHome     func()
	askVoice     func()                       // lets the page say what to listen for
	tell         func(event string, data any) // to the page
	quit         func(exitCode int)
	installed    map[string]bool // when the launcher started, or since an application changed
	installedMu  sync.Mutex
	external     []config.App // our own programs, which the home screen does not list
	started      time.Time

	// Shared with the window of the PC, see settings_windows.go. main gives those that
	// change Windows, so that no test can reach them.
	secrets   preferences.Secrets
	download  preferences.Download
	setBoots  func(on bool) string
	uninstall func() string

	mu         sync.Mutex
	pending    bool // something saved only applies once the launcher has started again
	online     health
	bridge     health
	menu       Menu
	revision   uint64
	screen     string
	channel    string             // last one played
	unsaved    map[string]bool    // settings that could not be saved
	configTime time.Time          // of the file, as last read or written
	clientTime time.Time          // of youtubeFile
	stopPlay   context.CancelFunc // gives up on starting an item
	heard      VoiceView
	stopVoice  context.CancelFunc   // gives up on listening
	trial      *speech.Reader       // of the voice just chosen, or nil
	spoken     *phone.Microphone    // the next one to listen to, instead of the usual ones
	line       phone.Line           // that the page has to fill
	looked     map[string]time.Time // when a phone last looked at a module
	multi      multitask
	videos     videos
	cast       casting
	web        web
	sleeper    *sleeptimer.Timer
	// What sleeps and pauses the PC: main gives the real ones, so that no test
	// can reach them.
	suspend func() error
	// finish closes an application and waits.
	finish func(id string)
	// screenOff turns the screen off, once the button that asked for it is released.
	screenOff func() error
	pauseAll  func()
	// phonePower carries out a choice of the Power menu made on a phone: given by
	// main too.
	phonePower func(action string) error
	phoneNoise buttonNoise
	// settingsPages are those of the page, for phones, and wantCards asks for a look
	// at the wired cards; both under mu.
	settingsPages []PhonePage
	wantCards     bool
	stats         stats.Session // releases itself when not asked any more
	// phoneLooks is the same for the phones.
	phoneLooks stats.Session
	screenTime *screentime.Log
	volumeBar  *volumebar.Bar

	livesMu   sync.Mutex // not with mu
	livesFile string     // for the player of Twitch
	lives     []byte     // as last written
}

// playerID is an application that the home screen does not list. The player is a
// program of its own, because Wails exposes the Launcher service to every window
// of this one.
const playerID = "twitch-player"

// paths tells where files are.
type paths struct {
	config   string // may not exist
	programs string
	data     string
}

func newLauncher(cfg config.Launcher, configError bool, at paths, log *slog.Logger) *Launcher {
	l := &Launcher{cfg: cfg, configPath: at.config, configError: configError, log: log, started: time.Now(), stopPlay: func() {}, stopVoice: func() {}, tell: func(string, any) {}, openFirewall: func() error { return nil }, line: phone.Line{Mode: phone.ModeOrder}, unsaved: make(map[string]bool), looked: make(map[string]time.Time), configTime: modified(at.config), multi: newMultitask()}
	l.secrets = preferences.Secrets(at.data)
	l.external = []config.App{
		{ID: playerID, Name: "Twitch", Exe: filepath.Join(at.programs, programs.TwitchPlayer), Disposable: true},
		{ID: browserID, Name: "Internet", Exe: filepath.Join(at.programs, programs.Browser), Disposable: true},
		{ID: videoID, Name: "Vidéo", Exe: filepath.Join(at.programs, programs.VideoPlayer), Disposable: true},
		{ID: airplayID, Name: "AirPlay", Exe: airplayExe(at.data), Disposable: true},
		{ID: miracastID, Name: "Miracast", Exe: filepath.Join(at.programs, programs.Miracast), Disposable: true},
	}
	list, installed := l.programs(cfg.Apps)
	l.installed = installed
	l.apps = apps.NewManager(list, log, l.appsChanged, l.appClosed)
	host := update.Host{
		Changed: l.publish,
		Automatic: func() bool {
			l.mu.Lock()
			defer l.mu.Unlock()
			return l.cfg.AutoUpdate
		},
		Quiet:     l.quiet,
		KeepAwake: update.KeepAwake,
		Restart:   func() { l.quit(shell.ExitRestart) },
	}
	// Only the installed programs are replaced, not a copy of them.
	if dir, err := programs.Dir(); err == nil && strings.EqualFold(dir, at.programs) {
		host.Install = func(ctx context.Context, version string) error {
			l.showHome()
			return update.Install(ctx, dir, version)
		}
	}
	l.update = update.New(update.Dir(at.data), update.ReadResult(at.programs), host, log.With("source", "update"))
	clientID := cfg.Twitch.ClientID
	if clientID == "" {
		clientID = twitch.BuiltInClientID
	}
	l.livesFile = filepath.Join(at.data, twitch.LivesFile)
	l.twitch = twitch.New(clientID, secret.File(filepath.Join(at.data, "twitch.token")),
		log.With("source", "twitch"), l.twitchChanged)
	l.newSleeper()
	l.newScreenTime(at.data)
	l.volumeBar = volumebar.New()
	l.newVideos(at.data)
	l.newCast(at)
	l.newPhotos(at.data)
	l.newModules(at.data)
	l.newNews(at.data)
	l.newRadio(at.data)
	l.newConnections()
	l.newBrowser(at.data, at.programs)
	l.newAssistant(at.data)
	l.dataDir, l.noiseClient = at.data, &http.Client{Timeout: noisePicture}
	l.soundNoise = playNoise
	l.writeRecipe = func(ctx context.Context, model, question string) ([]byte, error) {
		return assistant.NewGroq(l.groqKey(), model).Write(ctx, noise.Instructions, question, "noise", noise.Schema())
	}
	l.newVoice(at.data)
	l.newPhone(at.data)
	device := cfg.Jellyfin.Device
	if device == "" {
		device, _ = os.Hostname()
	}
	l.jellyfin = jellyfin.New(cfg.Jellyfin.URL, device, secret.File(filepath.Join(at.data, "jellyfin.token")),
		log.With("source", "jellyfin"), l.publish)
	l.youtubeFile = filepath.Join(at.data, youtube.ClientFile)
	l.clientTime = modified(l.youtubeFile)
	credentials, err := youtube.LoadCredentials(secret.File(l.youtubeFile))
	if err != nil {
		log.Error("no YouTube", "error", err)
	}
	l.youtube = youtube.New(credentials, secret.File(filepath.Join(at.data, "youtube.token")),
		log.With("source", "youtube"), l.publish)
	if err := l.youtube.Personalize(region(), secret.File(filepath.Join(at.data, "youtube.launched"))); err != nil {
		log.Warn("what was started on YouTube is forgotten", "error", err)
	}
	l.checkHealth()
	return l
}

// Snapshot returns the current state. Later changes arrive as events.
func (l *Launcher) Snapshot() Snapshot {
	l.mu.Lock()
	s := Snapshot{UI: l.cfg.UI, Online: l.online.good, Bridge: l.bridge.good, ConfigError: l.configError, Menu: l.menu, Screen: l.screen}
	s.Twitch.Player.Channel = l.channel
	s.Twitch.Adding = l.isAdding()
	s.Twitch.Replacing = s.Twitch.Adding && l.multi.adding.replacing
	s.Twitch.Leaving = s.Twitch.Adding && l.multi.adding.leaving
	s.Settings = Settings{Chat: l.cfg.Twitch.Chat, Streams: l.cfg.Twitch.Language, Cards: streamCards(l.cfg.Twitch.Grouped), Engine: l.cfg.Assistant.Engine, Models: l.models, Voices: l.voices, Voice: speech.Choose(l.voices, l.cfg.Assistant.Voice), Recognitions: l.recognitions, Recognition: cmp.Or(l.cfg.Assistant.Recognition, config.RecognitionAuto), AutoUpdate: l.cfg.AutoUpdate, Shortcuts: !l.cfg.ShortcutsOff, RemoteNoise: l.cfg.Noise(), Gibbon: l.cfg.GibbonOften(), Scream: l.cfg.ScreamOften(), Unsaved: len(l.unsaved) > 0, Server: l.cfg.Jellyfin.URL}
	s.Noise = l.noise.view
	s.Voice, s.Reading, s.Sleep = l.heard, l.multi.voices > 0, l.sleeper.State()
	list, images, shown := l.cfg.Apps, l.siteImages(), l.siteTile()
	s.Browser, s.Stage = l.browserState(), l.stageView()
	s.Video, s.VideoEngine, s.Cast = l.videoView(), l.videos.engine, l.castView()
	l.revision++
	s.Revision = l.revision
	l.mu.Unlock()
	l.nameStreams(s.Stage.Open)
	states := make(map[string]apps.State)
	for _, state := range l.apps.States() {
		states[state.ID] = state
	}
	for i, app := range list {
		s.Settings.Apps = append(s.Settings.Apps, AppSetting{app.ID, app.Name, app.Hidden, app.URL != "" || l.has(app.ID)})
		if app.Hidden || l.absent(app) {
			continue
		}
		state, external := states[app.ID]
		if i == shown {
			state, external = states[browserID]
		}
		if !external {
			state.Status = apps.StatusIdle
		}
		s.Apps = append(s.Apps, AppView{app.ID, app.Name, app.Icon, images[app.ID], app.Hue, app.View, app.URL, app.Source, state.Status, state.Reason})
	}
	s.Twitch.State, s.Jellyfin, s.YouTube = l.twitch.State(), l.jellyfin.State(), l.youtube.State()
	s.Update, s.Modules, s.Assistant = l.update.State(), l.moduleStates(), l.assistant.State()
	s.Phone = l.phone.State()
	s.News = l.news.State()
	s.Photos = l.photos.State()
	s.Device = l.device()
	s.Radio = l.radio.State()
	s.Connections = l.connections.State()
	s.Twitch.Player = player(s.Twitch.Player.Channel, states[playerID])
	return s
}

// absent reports whether an application is left out of the home screen until it is
// installed. Only Steam is: the installer offers the others.
func (l *Launcher) absent(app config.App) bool { return app.Steam() && !l.has(app.ID) }

// appList returns every application, hidden ones included.
func (l *Launcher) appList() []config.App {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cfg.Apps
}

// Open starts an application or brings it back, or shows a built-in screen.
func (l *Launcher) Open(id string) error {
	for _, app := range l.appList() {
		if app.ID != id {
			continue
		}
		if opened, err := l.openTile(app); opened {
			return err
		}
		if app.View != "" {
			if app.View == config.ViewTwitch && l.isOpen(playerID) {
				return l.SwitchTo(playerID)
			}
			if isCast(app.View) && (l.isOpen(app.View) || l.isMusic(app.View)) {
				return l.SwitchTo(app.View) // a device shows its screen, or plays
			}
			return l.Show(app.View)
		}
	}
	if id == playerID || id == browserID || id == videoID || isCast(id) {
		return apps.ErrUnknown // it needs a channel, an address or a device
	}
	l.hush()
	return l.bring(id)
}

// PlayItem starts something that the Jellyfin server offers, in the application
// that plays it.
func (l *Launcher) PlayItem(id string) error {
	item, known := l.jellyfin.Find(id)
	list := l.appList()
	i := slices.IndexFunc(list, func(app config.App) bool { return app.Source == config.SourceJellyfin })
	if !known || i < 0 {
		return errors.New("nothing to play this item, or with")
	}
	ctx, cancel := context.WithCancel(context.Background())
	l.mu.Lock()
	l.stopPlay()
	l.stopPlay = cancel
	l.mu.Unlock()
	l.hush()
	if err := l.bring(list[i].ID); err != nil {
		return err
	}
	l.media.Played(itemChoice(item))
	go func() {
		defer cancel()
		// Without it the application still shows, on its own home page.
		started := time.Now()
		err := l.jellyfin.Play(ctx, item)
		switch {
		case err == nil:
			l.log.Info("item sent to the player", "after", time.Since(started).String())
		case ctx.Err() == nil:
			l.log.Error("cannot start the item", "error", err)
		}
	}()
	return nil
}

// YouTubeChannel returns the latest videos of a channel. The page words the errors.
func (l *Launcher) YouTubeChannel(ctx context.Context, id string) ([]youtube.Video, error) {
	videos, err := l.youtube.Channel(ctx, id)
	if err != nil {
		l.log.Warn("cannot open a YouTube channel", "error", err)
	}
	return videos, err
}

// SearchJellyfin looks for films and series in the whole library. PlayItem starts
// what it returns.
func (l *Launcher) SearchJellyfin(ctx context.Context, text string) ([]jellyfin.Item, error) {
	items, err := l.jellyfin.Search(ctx, text)
	if err != nil {
		l.log.Warn("cannot search Jellyfin", "error", err)
	}
	return items, err
}

// SearchYouTube looks for videos in the subscriptions, then in all of YouTube when
// they have nothing or when everywhere is set: Google allows few searches a day.
// PlayVideo starts what it returns.
func (l *Launcher) SearchYouTube(ctx context.Context, text string, everywhere bool) ([]youtube.Video, error) {
	if !everywhere {
		videos, err := l.youtube.Followed(ctx, text)
		if err != nil {
			l.log.Warn("cannot search the YouTube subscriptions", "error", err)
		} else if len(videos) > 0 {
			return videos, nil
		}
	}
	videos, err := l.youtube.Search(ctx, text)
	if err != nil {
		l.log.Warn("cannot search YouTube", "error", err)
	}
	return videos, err
}

// PlayVideo starts a video that the YouTube rows, channels or searches gave, in the
// application that plays it.
func (l *Launcher) PlayVideo(id string) error {
	video, known := l.youtube.Find(id)
	list := l.appList()
	i := slices.IndexFunc(list, func(app config.App) bool { return app.Source == config.SourceYouTube })
	if !known || i < 0 {
		return errors.New("nothing to play this video, or with")
	}
	l.mu.Lock()
	l.stopPlay()
	l.mu.Unlock()
	l.hush()
	if err := l.bring(list[i].ID, "--deeplink", video.Address()); err != nil {
		return err
	}
	l.media.Played(videoChoice(video))
	if err := l.youtube.Played(video); err != nil {
		l.log.Warn("the video started will not be remembered", "error", err)
	}
	return nil
}

// Show opens a built-in screen, from the home screen or the Power menu.
func (l *Launcher) Show(screen string) error {
	if !slices.Contains([]string{screenTwitch, screenJellyfin, screenYouTube, screenSettings, screenServer, screenAssistant, screenPhone, screenNews, screenFeeds, screenBrowser, screenStats, screenPhotos, screenRadio, screenWiFi, screenEthernet, screenBluetooth, screenAirPlay, screenMiracast}, screen) && !l.ofModule(screen) {
		return fmt.Errorf("unknown screen %q", screen)
	}
	if screen == screenPhone {
		l.openPhones()
	}
	if screen == screenSettings {
		l.findModels()
	}
	if screen == screenPhotos {
		l.photos.Refresh() // photos may have been added
	}
	l.setScreen(screen)
	if l.layer() != stage.Page {
		l.arrange(func(s *stage.Stage) {
			if !floats(screen) || !s.Over(stage.Menu) {
				s.Keep() // heard until something else is
			}
		})
	}
	l.setMenu(Menu{})
	return nil
}

// findModels lists those of the engine in use, for the settings screen.
func (l *Launcher) findModels() {
	l.mu.Lock()
	defer l.mu.Unlock()
	engine, address, list := l.cfg.Assistant.Engine, l.cfg.Assistant.Address, l.listModels
	l.models = nil
	if remote := map[string][]assistant.Advised{
		config.EngineClaude: assistant.ClaudeModels, config.EngineGroq: assistant.GroqModels,
	}[engine]; remote != nil {
		for _, m := range remote {
			l.models = append(l.models, m.ID)
		}
		return
	}
	if list == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		models, err := list(ctx, address)
		if err != nil {
			l.log.Info("no list of models", "error", err)
			return
		}
		l.mu.Lock()
		if l.cfg.Assistant.Engine == engine { // not changed meanwhile
			l.models = models
		}
		l.mu.Unlock()
		l.publish()
	}()
}

// SetOption changes a setting now, and for the next times if it can be saved.
func (l *Launcher) SetOption(name, value string) error {
	if name == "model" && value != "" && !preferences.ValidModel(value) {
		return fmt.Errorf("%q is not the name of a model", value)
	}
	if name == "remoteNoise" && !fart.Valid(value) {
		return fmt.Errorf("unknown noise %q", value)
	}
	if name == "gibbon" && !gibbon.Valid(value) {
		return fmt.Errorf("unknown frequency %q of the gibbon", value)
	}
	if name == "scream" && !scream.Valid(value) {
		return fmt.Errorf("unknown frequency %q of the screams", value)
	}
	number, err := strconv.Atoi(value)
	if (name == "saverDelay" || name == "scale" || name == "transparency") && err != nil {
		return fmt.Errorf("%s: %q is not a number", name, value)
	}
	set := map[string]func(*config.Launcher){
		"language":   func(c *config.Launcher) { c.UI.Language = value },
		"theme":      func(c *config.Launcher) { c.UI.Theme = value },
		"layout":     func(c *config.Launcher) { c.UI.Layout = value },
		"keyboard":   func(c *config.Launcher) { c.UI.Keyboard = value },
		"saver":      func(c *config.Launcher) { c.UI.Saver = value },
		"saverDelay": func(c *config.Launcher) { c.UI.SaverDelay = number },
		"motion": func(c *config.Launcher) {
			// The default is left out of the file, which older versions can then read.
			if c.UI.Motion = value; value == "system" {
				c.UI.Motion = ""
			}
		},
		"scale": func(c *config.Launcher) {
			if c.UI.Scale = number; number == 100 {
				c.UI.Scale = 0
			}
		},
		"highlight": func(c *config.Launcher) {
			if c.UI.Highlight = value; value == "normal" {
				c.UI.Highlight = ""
			}
		},
		"transparency": func(c *config.Launcher) { c.UI.Transparency = number },
		"discoverOff":  func(c *config.Launcher) { c.UI.DiscoverOff = value },
		"weatherOff":   func(c *config.Launcher) { c.UI.WeatherOff = value },
		"airplay":      func(c *config.Launcher) { c.Cast.AirPlay = value == "true" },
		"airplayNetwork": func(c *config.Launcher) {
			if c.Cast.AirPlayCard = value; value == "all" {
				c.Cast.AirPlayCard = ""
			}
		},
		"airplayCode":  func(c *config.Launcher) { c.Cast.AirPlayOpen = value == "false" },
		"miracastCode": func(c *config.Launcher) { c.Cast.MiracastOpen = value == "false" },
		"miracast":     func(c *config.Launcher) { c.Cast.Miracast = value == "true" },
		"shortcuts":    func(c *config.Launcher) { c.ShortcutsOff = value == "false" },
		"remoteNoise": func(c *config.Launcher) {
			if c.RemoteNoise = value; value == fart.Normal {
				c.RemoteNoise = ""
			}
		},
		"gibbon": func(c *config.Launcher) {
			if c.Gibbon = value; value == gibbon.Sometimes {
				c.Gibbon = ""
			}
		},
		"scream": func(c *config.Launcher) {
			if c.Scream = value; value == scream.Off {
				c.Scream = ""
			}
		},
		"autoUpdate":   func(c *config.Launcher) { c.AutoUpdate = value == "true" },
		"evening":      func(c *config.Launcher) { c.UI.Evening = value == "true" },
		"eveningFrom":  func(c *config.Launcher) { c.UI.EveningFrom = value },
		"eveningUntil": func(c *config.Launcher) { c.UI.EveningUntil = value },
		"eveningTheme": func(c *config.Launcher) { c.UI.EveningTheme = value },
		"chat":         func(c *config.Launcher) { c.Twitch.Chat = value == "true" },
		"streams":      func(c *config.Launcher) { c.Twitch.Language = value },
		"streamCards":  func(c *config.Launcher) { c.Twitch.Grouped = value == cardsOne },
		"voice":        func(c *config.Launcher) { c.Assistant.Voice = value },
		"recognition":  func(c *config.Launcher) { c.Assistant.Recognition = value },
		"engine":       func(c *config.Launcher) { c.Assistant.Engine = value },
		"ads":          func(c *config.Launcher) { c.Browser.ShowAds = value != "true" }, // blocked or not
		"search":       func(c *config.Launcher) { c.Browser.Search = value },
		"cookies":      func(c *config.Launcher) { c.Browser.ShowCookies = value == "shown" },
		"model": func(c *config.Launcher) {
			switch c.Assistant.Engine {
			case config.EngineClaude:
				c.Assistant.ClaudeModel = value
			case config.EngineGroq:
				c.Assistant.GroqModel = value
			default:
				c.Assistant.Model = value
			}
		},
	}[name]
	if set == nil {
		return fmt.Errorf("unknown option %q", name)
	}
	l.mu.Lock()
	set(&l.cfg)
	_ = l.save(name, func(c *config.Launcher) error { // shown as not saved
		set(c)
		return nil
	})
	if name == "ads" || name == "cookies" {
		l.keepWeb()
	}
	l.mu.Unlock()
	switch name {
	case "engine":
		l.findModels()
	case "voice":
		l.tryVoice()
	case "remoteNoise":
		l.pressNoise()
	case "gibbon":
		l.singGibbon()
	case "scream":
		go l.scream()
	case "airplay":
		l.followAirPlay(true)
	case "airplayCode", "airplayNetwork":
		if l.castWanted().AirPlay && l.cast.installed() {
			l.followAirPlay(false)
		}
	case "miracast", "miracastCode":
		l.followMiracast(false)
	case "transparency":
		poke(l.multi.wake)
	}
	l.publish()
	return nil
}

// save changes the file, and remembers whether it could. l.mu is held.
func (l *Launcher) save(name string, change func(*config.Launcher) error) error {
	current := false
	err := config.EditLauncher(l.configPath, func(c *config.Launcher) error {
		// A change made elsewhere must still be noticed.
		current = modified(l.configPath).Equal(l.configTime)
		return change(c)
	})
	if delete(l.unsaved, name); err != nil {
		l.unsaved[name] = true
		l.log.Error("cannot save a setting", "option", name, "error", err)
	}
	if current {
		l.configTime = modified(l.configPath)
	}
	return err
}

// SetAppHidden removes an application from the home screen, or puts it back.
func (l *Launcher) SetAppHidden(id string, hidden bool) error {
	set := func(list []config.App) []config.App {
		list = slices.Clone(list) // others may be reading it
		for i := range list {
			if list[i].ID == id {
				list[i].Hidden = hidden
			}
		}
		return list
	}
	l.mu.Lock()
	next := set(l.cfg.Apps)
	if !slices.ContainsFunc(next, func(a config.App) bool { return !a.Hidden && !l.absent(a) }) {
		l.mu.Unlock()
		return errors.New("at least one application must show")
	}
	l.cfg.Apps = next
	_ = l.save("apps", func(c *config.Launcher) error {
		c.Apps = set(c.Apps)
		return nil
	})
	l.mu.Unlock()
	l.publish()
	return nil
}

// SetAppOrder sorts the applications of the home screen. ids are all those that
// show; the hidden ones stay where they are.
func (l *Launcher) SetAppOrder(ids []string) error {
	l.mu.Lock()
	next, err := reorder(l.cfg.Apps, ids, l.absent)
	if err != nil {
		l.mu.Unlock()
		return err
	}
	l.cfg.Apps = next
	_ = l.save("apps", func(c *config.Launcher) error {
		list, err := reorder(c.Apps, ids, l.absent)
		if err == nil {
			c.Apps = list
		}
		return err
	})
	l.mu.Unlock()
	l.publish()
	return nil
}

// reorder returns a sorted copy: others may be reading list. An absent application that
// ids leave out stays where it is.
func reorder(list []config.App, ids []string, absent func(config.App) bool) ([]config.App, error) {
	still := func(app config.App) bool {
		return app.Hidden || absent(app) && !slices.Contains(ids, app.ID)
	}
	shown := make(map[string]config.App)
	for _, app := range list {
		if !still(app) {
			shown[app.ID] = app
		}
	}
	if len(ids) != len(shown) {
		return nil, errors.New("not the applications that show")
	}
	next := slices.Clone(list)
	at := 0
	for i := range next {
		if still(next[i]) {
			continue
		}
		app, ok := shown[ids[at]]
		if !ok {
			return nil, fmt.Errorf("application %q does not show, or twice", ids[at])
		}
		delete(shown, ids[at])
		next[i] = app
		at++
	}
	return next, nil
}

// Answers of SetServer.
const (
	serverSaved       = ""
	serverInvalid     = "invalid"
	serverUnreachable = "unreachable"
	serverUnsaved     = "unsaved"
)

// SetServer changes the address of the Jellyfin server and starts the launcher
// again. Unless force is set, the server must answer.
func (l *Launcher) SetServer(address string, force bool) string {
	address, err := config.Server(address)
	if err != nil {
		return serverInvalid
	}
	if address != "" && !force && !jellyfin.Reachable(context.Background(), address) {
		return serverUnreachable
	}
	l.mu.Lock()
	err = l.save("server", func(c *config.Launcher) error {
		c.Jellyfin.URL = address
		return nil
	})
	l.mu.Unlock()
	if err != nil {
		return serverUnsaved
	}
	l.log.Info("the Jellyfin server changed, starting again")
	l.quit(shell.ExitRestart)
	return serverSaved
}

func modified(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

// configChanged reports whether another program, normally the configuration
// window, changed the settings, and whether starting again disturbs nobody.
func (l *Launcher) configChanged() bool {
	l.mu.Lock()
	changed := !modified(l.configPath).Equal(l.configTime) || !modified(l.youtubeFile).Equal(l.clientTime)
	l.mu.Unlock()
	if !changed || !apps.InFront() || l.updating() || l.sleeper.State().Minutes > 0 {
		return false
	}
	return !slices.ContainsFunc(l.apps.States(), func(s apps.State) bool {
		return s.Status == apps.StatusRunning || s.Status == apps.StatusStarting
	})
}

// SignOut forgets the account of a service.
func (l *Launcher) SignOut(service string) error {
	switch service {
	case screenTwitch:
		l.twitch.SignOut()
	case screenJellyfin:
		l.jellyfin.SignOut()
	case screenYouTube:
		l.youtube.SignOut()
	default:
		return fmt.Errorf("unknown service %q", service)
	}
	l.media.Forget(service) // sources have the same names
	l.names.forget()
	return nil
}

// Alive is called regularly by the page; see watchdog.
func (l *Launcher) Alive() {
	l.alive.Store(true)
	l.usable.Do(func() {
		l.log.Info("home screen usable", "after", time.Since(l.started).String())
		// Held until the program ends.
		if _, err := bridgestate.Hold(update.Usable(update.Version)); err != nil {
			l.log.Warn("an update would not notice that this version works", "error", err)
		}
	})
}

// ContinueUpdate checks for an update, or installs the one that is ready.
func (l *Launcher) ContinueUpdate() { l.update.Continue() }

// updating reports whether the programs are being replaced: nothing else may
// start meanwhile.
func (l *Launcher) updating() bool { return l.update.State().Status == update.StatusInstalling }

// quiet reports whether an update would disturb nobody.
func (l *Launcher) quiet() bool {
	// Starting again would forget the sleep timer.
	if l.sleeper.State().Minutes > 0 {
		return false
	}
	if !apps.InFront() || update.SinceInput() < time.Minute || time.Since(time.Unix(0, l.padAt.Load())) < time.Minute {
		return false
	}
	if l.radio.Playing() || l.cast.music.Music() != nil || l.isOpen(airplayID) || l.isOpen(miracastID) {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), pauseTimeout)
	defer cancel()
	playing, err := media.Playing(ctx)
	return err == nil && playing == 0
}

// floats reports whether a screen is a panel in the middle, which leaves the
// application under it.
func floats(screen string) bool {
	return screen == screenSettings || screen == screenPhone || screen == screenStats
}

// CloseScreen goes back to the home screen, or to the application under a panel.
func (l *Launcher) CloseScreen() {
	l.setScreen(screenHome)
	if l.layer() == stage.Menu {
		l.ReturnToApp()
	}
}

// closePanel closes the one over an application, if any.
func (l *Launcher) closePanel() {
	l.mu.Lock()
	open := floats(l.screen) && l.multi.stage.Layer() != stage.Page
	l.mu.Unlock()
	if open {
		l.setScreen(screenHome)
	}
}

func (l *Launcher) setScreen(screen string) {
	l.mu.Lock()
	changed := l.screen != screen
	l.screen = screen
	if changed { // under the lock, for the last screen to win
		l.multi.adding = nil
		l.twitch.Leave()
		l.jellyfin.Leave()
		l.youtube.Leave()
		l.phone.AllowPairing(screen == screenPhone)
		l.connections.Wake()
		switch screen {
		case screenAssistant:
			// Not under this lock, which it takes.
			go l.assistant.Warm(context.Background(), l.cfg.UI.Language)
		case screenTwitch:
			l.twitch.Enter()
		case screenJellyfin:
			l.jellyfin.Enter()
		case screenYouTube:
			l.youtube.Enter()
		}
	}
	l.mu.Unlock()
	if !changed {
		return
	}
	l.hush()
	l.publish()
	poke(l.multi.wake)
}

// Cancel gives up on an application that is still starting.
func (l *Launcher) Cancel() {
	l.mu.Lock()
	l.stopPlay()
	l.mu.Unlock()
	l.apps.LeaveApp()
}

// goHome is what the Home button does. Over an application, the first press shows
// the home screen without hiding it, and the second one pauses it. What is heard behind
// another screen goes on until Home is pressed on the home screen.
func (l *Launcher) goHome() {
	l.hush()
	l.CancelVideoEngine()
	l.setMenu(Menu{})
	l.CloseVoice(false)
	l.CancelPending()
	l.Cancel()
	over := l.layer()
	l.mu.Lock()
	elsewhere := l.screen != screenHome
	l.mu.Unlock()
	l.setScreen(screenHome)
	l.arrange(func(s *stage.Stage) {
		switch {
		case listedOverPage(s):
			s.Return() // only the list closes: what is heard goes on
		case over == stage.Home || !s.Over(stage.Home) && !elsewhere:
			s.Leave()
		}
	})
	l.showHome()
	l.refreshItems()
}

// refreshItems shows how far the user got. The server learns it with a delay.
func (l *Launcher) refreshItems() { time.AfterFunc(itemsDelay, l.jellyfin.Refresh) }

// refreshAll is for Discover, once the PC wakes up: the timers slept as well. YouTube
// only asks again when its quota allows it.
func (l *Launcher) refreshAll() {
	time.AfterFunc(itemsDelay, func() {
		l.jellyfin.Refresh()
		l.twitch.Refresh()
		l.youtube.Refresh()
	})
}

// togglePower is what the Power button does.
func (l *Launcher) togglePower() {
	l.mu.Lock()
	open := l.menu.Open
	l.mu.Unlock()
	if open {
		l.CloseMenu()
		return
	}
	l.CloseVoice(false)
	l.CancelPending()
	l.Cancel()
	l.closeList()
	l.setMenu(Menu{Open: true})
	l.closePanel()
	l.arrange(func(s *stage.Stage) { s.Over(stage.Menu) })
	l.showHome()
}

// ToggleMenu is the Power button of those who use a keyboard, a mouse or a
// controller.
func (l *Launcher) ToggleMenu() {
	if !l.updating() {
		l.togglePower()
	}
}

// CloseMenu goes back to where the menu was opened.
func (l *Launcher) CloseMenu() {
	l.setMenu(Menu{})
	l.ReturnToApp()
}

// Power carries out a choice of the menu.
func (l *Launcher) Power(action string) error {
	l.log.Info("power menu", "action", action)
	var err error
	switch action {
	case "sleep":
		awake := l.sleeper.Take()
		err = l.sleepNow()
		awake()
	case "black":
		l.setMenu(Menu{Open: true, Black: true})
	case "screenoff":
		// Black as well: some TVs stay on, and a video may turn the screen on again.
		l.setMenu(Menu{Open: true, Black: true})
		go func() {
			if err := l.screenOff(); err != nil {
				l.log.Warn("the screen is only black", "error", err)
			}
		}()
	case "closeapps":
		l.closeApps()
	case "restart":
		_ = l.sleeper.Set(0)
		err = power.Restart()
	case "shutdown":
		_ = l.sleeper.Set(0)
		err = power.ShutDown()
	case "desktop":
		l.quit(shell.ExitDesktop)
	default:
		return fmt.Errorf("unknown action %q", action)
	}
	if err != nil {
		l.log.Error("power menu", "action", action, "error", err)
		l.setMenu(Menu{Open: true, Failed: true})
	}
	return nil
}

func (l *Launcher) setMenu(menu Menu) {
	l.mu.Lock()
	changed := l.menu != menu
	l.menu = menu
	l.mu.Unlock()
	if changed {
		l.publish()
		poke(l.multi.wake)
	}
}

func (l *Launcher) pauseNow() int {
	ctx, cancel := context.WithTimeout(context.Background(), pauseTimeout)
	defer cancel()
	paused, err := media.PausePlaying(ctx)
	if err != nil {
		l.log.Error("cannot pause playback", "error", err)
	}
	return paused
}

func (l *Launcher) publish() { l.emit(l.Snapshot()) }

// checkHealth reports whether anything changed.
func (l *Launcher) checkHealth() bool {
	online, bridge := netstate.Online(), bridgestate.Held(bridgestate.Ready)
	starting := time.Since(l.started) < startGrace
	l.mu.Lock()
	defer l.mu.Unlock()
	before := [2]bool{l.online.good, l.bridge.good}
	l.online.update(online, starting)
	l.bridge.update(bridge, starting)
	return before != [2]bool{l.online.good, l.bridge.good}
}

// health is good until proven otherwise: a service that never worked gets some
// time to start, one that worked before does not.
type health struct{ good, worked bool }

func (h *health) update(works, starting bool) {
	h.worked = h.worked || works
	h.good = works || (starting && !h.worked)
}

func (l *Launcher) watchHealth(ctx context.Context) {
	ticker := time.NewTicker(healthInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if l.checkHealth() {
				l.log.Info("health changed", "online", l.Snapshot().Online, "bridge", l.Snapshot().Bridge)
				l.publish()
			}
			if l.configChanged() {
				l.log.Info("the settings file changed, starting again")
				l.quit(shell.ExitRestart)
				return
			}
		}
	}
}
