package main

// What a phone does so that it can control all that the TV can.

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/assistant"
	"tivilauncher/internal/connections"
	"tivilauncher/internal/news"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/voice"
	"tivilauncher/internal/volume"
	"tivilauncher/internal/youtube"
)

const (
	powerDelay  = 500 * time.Millisecond // for the phone to get its answer first
	maxQuestion = 300                    // characters asked by a phone
	maxFact     = 100
	maxChat     = 500
)

// phonePowers are the choices of the Power menu that a phone has. The desktop is
// not one: there is no remote for phones there.
var phonePowers = []string{"sleep", "screenoff", "black", "closeapps", "restart", "shutdown"}

// PhonePage is a page of the settings, as the TV shows it.
type PhonePage struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Options []PhoneOption `json:"options"`
}

// PhoneOption is a setting. One without values only leads to a screen of the TV.
type PhoneOption struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Help   string       `json:"help"`
	Group  string       `json:"group"`
	Value  string       `json:"value"`
	State  string       `json:"state"`
	Values []PhoneValue `json:"values"`
	Many   bool         `json:"many"` // several values, between commas
	Screen string       `json:"screen"`
}

// PhoneValue is a choice of a setting.
type PhoneValue struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Note string `json:"note"`
}

type phoneCommands struct {
	Volume int  `json:"volume"` // -1 without an audio output
	Muted  bool `json:"muted"`
}

type phoneWiFi struct {
	WiFi     connections.WiFi   `json:"wifi"`
	Ethernet []connections.Card `json:"ethernet"`
}

type phoneUpdate struct {
	Status    string `json:"status"`
	Current   string `json:"current"`
	Available string `json:"available"`
}

type phoneSettings struct {
	Pages   []PhonePage  `json:"pages"`
	Unsaved bool         `json:"unsaved"`
	Update  phoneUpdate  `json:"update"`
	Apps    []AppSetting `json:"apps"`
}

type phoneDone struct {
	Done bool `json:"done"`
}

type phoneAsked struct {
	Asked bool `json:"asked"` // the assistant answers, rather than the TV obeys
}

// phoneOrder is what comes with the orders below.
type phoneOrder struct {
	ID, Kind, Text, Method, Date, Time string
	Value                              *float64
	IDs                                []string
}

// number is the value of an order, which must be there.
func (o phoneOrder) number(most int) (int, error) {
	if o.Value == nil || !(*o.Value >= 0 && *o.Value <= float64(most)) || *o.Value != math.Trunc(*o.Value) {
		return 0, errNotForPhones
	}
	return int(*o.Value), nil
}

// phoneControl carries out an order of the list below. ours is false for the others.
func (l *Launcher) phoneControl(ctx context.Context, name string, argument json.RawMessage) (answer any, ours bool, err error) {
	var o phoneOrder
	// The arguments of the others are not all of these kinds.
	wrong := json.Unmarshal(argument, &o)
	do, known := map[string]func(context.Context, phoneOrder) (any, error){
		"look": l.phoneLook, "volume": l.phoneVolume, "control": l.phoneCommand, "power": l.phonePowerMenu,
		"timer": l.phoneTimer, "radio": l.phoneRadio, "news": l.phoneNews, "web": l.phoneWeb, "ask": l.phoneAsk,
		"connection": l.phoneConnection, "option": l.phoneOption, "app": l.phoneApp, "youtube": l.phoneChannel,
		"update": func(context.Context, phoneOrder) (any, error) { l.ContinueUpdate(); return nil, nil },
		"undo":   func(context.Context, phoneOrder) (any, error) { l.Undo(); return nil, nil },
		"place": func(_ context.Context, o phoneOrder) (any, error) {
			return nil, l.MoveCorner(apps.Place(o.ID))
		},
		"show": func(_ context.Context, o phoneOrder) (any, error) {
			l.makeWay()
			return nil, l.Show(o.ID)
		},
		"cast": func(_ context.Context, o phoneOrder) (any, error) {
			if o.Method != "forget" {
				return nil, errNotForPhones
			}
			return nil, l.ForgetCast()
		},
	}[name]
	switch {
	case name == "search" && o.Kind == "youtube":
		do, known = l.phoneVideos, true
	case name == "twitch" && o.Method == "say":
		do, known = l.phoneSay, true
	}
	if !known {
		return nil, false, nil
	}
	if wrong != nil {
		return nil, true, wrong
	}
	answer, err = do(ctx, o)
	return answer, true, err
}

// lookAt notes that a phone looks at something, and reports whether it has just begun.
func (l *Launcher) lookAt(what string) (begun bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	begun = time.Since(l.looked[what]) >= lookTime
	l.looked[what] = time.Now()
	return begun
}

// phoneLook is what a screen of the phone shows.
func (l *Launcher) phoneLook(_ context.Context, o phoneOrder) (any, error) {
	switch o.ID {
	case "commands":
		level, muted, err := volume.Read()
		if err != nil {
			return phoneCommands{Volume: -1}, nil
		}
		return phoneCommands{int(math.Round(float64(level) * 100)), muted}, nil
	case "radio":
		return l.radio.State(), nil
	case "news":
		return l.news.State(), nil
	case "web":
		l.mu.Lock()
		defer l.mu.Unlock()
		return l.browserState(), nil
	case "assistant":
		s := l.assistant.State()
		for i, choice := range s.Choices { // a copy
			if choice.Source == assistant.SourceJellyfin && choice.Image != "" {
				s.Choices[i].Image = "picture/" + choice.ID // a phone is not told the server
			}
		}
		return s, nil
	case "wifi":
		l.lookAtConnection(screenWiFi)
		s := l.connections.State()
		return phoneWiFi{s.WiFi, append([]connections.Card{}, s.Ethernet...)}, nil
	case "bluetooth":
		l.lookAtConnection(screenBluetooth)
		return l.connections.State().Bluetooth, nil
	case "settings":
		if l.lookAt(screenSettings) {
			l.findModels()
			l.publish() // for the page of the TV to give them
		}
		s := l.Snapshot()
		l.mu.Lock()
		pages := append([]PhonePage{}, l.settingsPages...)
		l.mu.Unlock()
		u := s.Update
		return phoneSettings{pages, s.Settings.Unsaved, phoneUpdate{string(u.Status), u.Current, u.Available}, s.Settings.Apps}, nil
	}
	return nil, errNotForPhones
}

// lookAtConnection keeps the hardware looked at, and at once the first time.
func (l *Launcher) lookAtConnection(screen string) {
	if !l.lookAt(screen) {
		return
	}
	l.mu.Lock()
	l.wantCards = l.wantCards || screen == screenWiFi
	l.mu.Unlock()
	l.connections.Wake()
}

// connectionScreen is the screen that the service of the connections looks after:
// that of the TV, or else what a phone looks at.
func (l *Launcher) connectionScreen() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.screen == screenWiFi || l.screen == screenEthernet || l.screen == screenBluetooth {
		return l.screen
	}
	// The wired cards are read once, then the Wi-Fi right after: only the screen of
	// the Wi-Fi makes it scan, and it does not read them.
	if l.wantCards {
		l.wantCards = false
		l.connections.Wake()
		return screenEthernet
	}
	latest, screen := time.Now().Add(-lookTime), l.screen
	for _, looked := range []string{screenWiFi, screenBluetooth} {
		if l.looked[looked].After(latest) {
			latest, screen = l.looked[looked], looked
		}
	}
	return screen
}

func (l *Launcher) phoneVolume(_ context.Context, o phoneOrder) (any, error) {
	if o.Method == "mute" {
		return nil, volume.ToggleMute()
	}
	percent, err := o.number(100)
	if err != nil {
		return nil, err
	}
	return nil, l.SetVolume(percent)
}

// phoneCommand acts on what plays.
func (l *Launcher) phoneCommand(_ context.Context, o phoneOrder) (any, error) {
	method := o.Method
	if !slices.Contains([]string{"toggle", "pause", "play", "next", "previous"}, method) {
		return nil, errNotForPhones
	}
	if (method == "toggle" || method == "pause") && l.radio.Playing() {
		l.StopRadio()
		return phoneDone{true}, nil
	}
	l.mu.Lock()
	main := l.multi.stage.Main()
	l.mu.Unlock()
	// Windows may not know our player of videos: it is told itself.
	if main == videoID && (!l.isMusic(airplayID) || l.layer() != stage.Page) {
		err := l.Video(method, 0)
		if err != nil {
			l.log.Warn("cannot control the video", "action", method, "error", err)
		}
		return phoneDone{err == nil}, nil
	}
	if method == "toggle" {
		if done, err := l.Control("pause"); done || err != nil {
			return phoneDone{done}, err
		}
		method = "play"
	}
	done, err := l.Control(method)
	return phoneDone{done}, err
}

func (l *Launcher) phonePowerMenu(_ context.Context, o phoneOrder) (any, error) {
	if !slices.Contains(phonePowers, o.Method) {
		return nil, errNotForPhones
	}
	obey := l.phonePower
	time.AfterFunc(powerDelay, func() {
		if err := obey(o.Method); err != nil {
			l.log.Error("power from a phone", "action", o.Method, "error", err)
		}
	})
	return nil, nil
}

// powerFromPhone is what main gives to phonePower.
func (l *Launcher) powerFromPhone(action string) error {
	// Black only shows in the menu, which may have to come above an application.
	if action == "black" || action == "screenoff" {
		l.mu.Lock()
		open := l.menu.Open
		l.mu.Unlock()
		if !open {
			l.togglePower()
		}
	}
	return l.Power(action)
}

func (l *Launcher) phoneTimer(_ context.Context, o phoneOrder) (any, error) {
	if o.Method == "later" {
		l.HideSleepWarning()
		return nil, nil
	}
	minutes, err := o.number(24 * 60)
	if err != nil {
		return nil, err
	}
	return nil, l.SetSleepTimer(minutes)
}

func (l *Launcher) phoneRadio(_ context.Context, o phoneOrder) (any, error) {
	switch o.Method {
	case "play":
		l.makeWay()
		return nil, l.PlayRadio(o.ID)
	case "stop":
		l.StopRadio()
		return nil, nil
	case "keep", "unkeep":
		return nil, l.SetRadioFavourite(o.ID, o.Method == "keep")
	}
	return nil, errNotForPhones
}

func (l *Launcher) phoneNews(_ context.Context, o phoneOrder) (any, error) {
	state := l.news.State()
	switch o.Method {
	case "read": // only an article of the list: a phone gives no address here
		i := slices.IndexFunc(state.Articles, func(a news.Article) bool { return a.ID == o.ID })
		if i < 0 {
			return nil, errNotForPhones
		}
		l.makeWay()
		return nil, l.OpenSite(state.Articles[i].URL)
	case "refresh":
		l.RefreshNews()
		return nil, nil
	case "on", "off":
		return nil, l.SetFeed(o.ID, o.Method == "on")
	case "add":
		return l.AddFeed(o.Text), nil
	case "remove":
		if !slices.ContainsFunc(state.Feeds, func(f news.Feed) bool { return f.ID == o.ID && f.Custom }) {
			return nil, errNotForPhones
		}
		l.RemoveFeed(o.ID)
		return nil, nil
	}
	return nil, errNotForPhones
}

func (l *Launcher) phoneWeb(_ context.Context, o phoneOrder) (any, error) {
	switch o.Method {
	case "open":
		l.makeWay()
		return nil, l.Browse(o.Text)
	case "keep":
		return nil, l.KeepSite(o.Text, o.Kind) // kind is its name
	case "pin", "unpin":
		return nil, l.PinSite(o.Text, o.Method == "pin")
	case "forget":
		return nil, l.ForgetSite(o.Text)
	}
	return nil, errNotForPhones
}

// phoneAsk obeys what is an order, and gives the rest to the assistant.
func (l *Launcher) phoneAsk(_ context.Context, o phoneOrder) (any, error) {
	if o.Method == "stop" {
		l.StopAnswer()
		return nil, nil
	}
	text := strings.TrimSpace(o.Text)
	if text == "" || utf8.RuneCountInString(text) > maxQuestion {
		return nil, errNotForPhones
	}
	intent := l.understand(text)
	if intent.Kind == voice.Ask {
		facts := assistant.Facts{Date: cut(o.Date, maxFact), Time: cut(o.Time, maxFact)}
		if err := l.Ask(text, facts); err != nil {
			return nil, err
		}
		return phoneAsked{true}, nil
	}
	l.mu.Lock()
	menu := l.menu
	l.mu.Unlock()
	if menu.Black {
		l.makeWay()
	} else if menu.Open {
		return nil, errBusy
	}
	l.tell("order", intent)
	return phoneAsked{false}, nil
}

// cut keeps the first characters of a text.
func cut(text string, most int) string {
	runes := []rune(text)
	return string(runes[:min(len(runes), most)])
}

// phoneConnection changes the Wi-Fi or the Bluetooth. The text of "join" is a
// password: it must be in no log and no error.
func (l *Launcher) phoneConnection(_ context.Context, o phoneOrder) (any, error) {
	// A pairing stops as soon as nobody looks at the Bluetooth any more.
	screen := screenWiFi
	if strings.Contains(o.Method, "bluetooth") || slices.Contains([]string{"search", "pair", "answer", "refuse"}, o.Method) {
		screen = screenBluetooth
	}
	do, known := map[string]func() string{
		"wifi-on":          func() string { return l.SwitchWiFi(true) },
		"wifi-off":         func() string { return l.SwitchWiFi(false) },
		"join":             func() string { return l.JoinWiFi(o.ID, o.Text) },
		"leave":            l.LeaveWiFi,
		"forget-wifi":      func() string { return l.ForgetWiFi(o.ID) },
		"bluetooth-on":     func() string { return l.SwitchBluetooth(true) },
		"bluetooth-off":    func() string { return l.SwitchBluetooth(false) },
		"search":           func() string { l.SearchBluetooth(); return "" },
		"pair":             func() string { return l.PairBluetooth(o.ID) },
		"answer":           func() string { l.AnswerPairing(o.Text, true); return "" },
		"refuse":           func() string { l.AnswerPairing("", false); return "" },
		"forget-bluetooth": func() string { return l.ForgetBluetooth(o.ID) },
	}[o.Method]
	if !known {
		return nil, errNotForPhones
	}
	l.lookAtConnection(screen)
	return do(), nil
}

// ShownSettings is told by the page of the TV: the words and the choices of the
// settings are its own, and a phone may only choose among them.
func (l *Launcher) ShownSettings(pages []PhonePage) {
	pages = slices.Clone(pages)
	for i := range pages { // a phone expects lists, never null
		pages[i].Options = append([]PhoneOption{}, pages[i].Options...)
		for j := range pages[i].Options {
			values := &pages[i].Options[j].Values
			*values = append([]PhoneValue{}, *values...)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.settingsPages = pages
}

func (l *Launcher) phoneOption(_ context.Context, o phoneOrder) (any, error) {
	l.mu.Lock()
	pages := l.settingsPages
	l.mu.Unlock()
	for _, page := range pages {
		for _, option := range page.Options {
			if option.ID == o.ID && option.accepts(o.Text) {
				return nil, l.SetOption(o.ID, o.Text)
			}
		}
	}
	return nil, errNotForPhones
}

// accepts tells whether a setting may take this text.
func (o PhoneOption) accepts(text string) bool {
	unknown := func(id string) bool {
		return !slices.ContainsFunc(o.Values, func(v PhoneValue) bool { return v.ID == id })
	}
	switch {
	case len(o.Values) == 0:
		return false
	case o.Many: // what is kept from another version stays
		kept := strings.Split(o.Value, ",")
		return text == "" || !slices.ContainsFunc(strings.Split(text, ","), func(id string) bool { return unknown(id) && !slices.Contains(kept, id) })
	}
	return !unknown(text)
}

func (l *Launcher) phoneApp(_ context.Context, o phoneOrder) (any, error) {
	switch o.Method {
	case "hide", "show":
		return nil, l.SetAppHidden(o.ID, o.Method == "hide")
	case "sort":
		return nil, l.SetAppOrder(o.IDs)
	}
	return nil, errNotForPhones
}

func (l *Launcher) phoneChannel(ctx context.Context, o phoneOrder) (any, error) {
	return l.YouTubeChannel(ctx, o.ID)
}

// phoneVideos searches all of YouTube. A failure gives nothing, and is logged.
func (l *Launcher) phoneVideos(ctx context.Context, o phoneOrder) (any, error) {
	found, _ := l.SearchYouTube(ctx, o.Text, true)
	return map[string]any{"youtube": append([]youtube.Video{}, found...)}, nil
}

// phoneSay writes in the chat of a channel.
func (l *Launcher) phoneSay(ctx context.Context, o phoneOrder) (any, error) {
	text := strings.TrimSpace(o.Text)
	if n := utf8.RuneCountInString(text); n == 0 || n > maxChat {
		return nil, errNotForPhones
	}
	if o.ID == "" {
		return nil, errors.Join(errNotForPhones, errors.New("no channel"))
	}
	return l.TwitchSay(ctx, o.ID, text)
}
