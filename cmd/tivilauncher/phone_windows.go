package main

import (
	"errors"
	"strings"
	"sync"
	"time"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/config"
	"tivilauncher/internal/fart"
	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/phone"
	"tivilauncher/internal/remote"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/voice"
	"tivilauncher/internal/volume"
)

const (
	pressTime     = 30 * time.Millisecond
	longPressTime = 700 * time.Millisecond
	// pickUp is how long the page may take to listen. It does not while the Power
	// menu is open.
	pickUp = 2 * time.Second
)

// phoneKeys are the buttons that are keys. The others are carried out here.
var phoneKeys = map[string]remote.Key{
	"up": remote.KeyUp, "down": remote.KeyDown, "left": remote.KeyLeft, "right": remote.KeyRight,
	"ok": remote.KeyEnter, "back": remote.KeyEscape, "erase": remote.KeyBackspace,
}

// PhoneText is what a phone writes in the line of the page.
type PhoneText struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

var errBusy = errors.New("not now")

func (l *Launcher) newPhone(data string) {
	host := phone.Host{Press: l.phonePress, Mouse: l.phoneMouse, Play: l.phonePlay, Game: l.phoneGame, Speak: l.phoneSpeak, Line: l.phoneLine, Write: l.phoneWrite, Changed: l.publish,
		Show: l.phoneShow, Do: l.phoneDo, Picture: l.phonePicture, Give: l.phoneGive, Take: l.phoneTake}
	l.phonePower = func(string) error { return errors.New("this launcher cannot do that") }
	l.phone = phone.New(data, l.cfg.Phone.Enabled, l.cfg.Phone.Card, host, l.log.With("source", "phone"))
}

// phonePress is a button of a phone.
func (l *Launcher) phonePress(name string) error {
	if l.updating() {
		return errBusy
	}
	if l.phoneNoise.sounds(name, time.Now()) {
		l.pressNoise()
	}
	switch name {
	case "ok-long":
		if l.layer() == stage.App {
			return pressKey(remote.KeyEnter, longPressTime)
		}
		l.tell("hold", nil)
		return nil
	case "home-long":
		l.holdHome()
		return nil
	case "home":
		l.goHome()
		return nil
	case "power":
		l.togglePower()
		return nil
	case "volume-up", "volume-down":
		return volume.Step(name == "volume-up")
	case "mute":
		return volume.ToggleMute()
	}
	key, ok := phoneKeys[name]
	if !ok {
		return errors.New("unknown button")
	}
	return pressKey(key, pressTime)
}

// phoneRepeat is longer than the time between two presses that a phone sends while a
// button is held.
const phoneRepeat = 200 * time.Millisecond

// buttonNoise tells the presses that make a noise from those of a button that is held.
type buttonNoise struct {
	mu   sync.Mutex
	name string
	at   time.Time
}

func (n *buttonNoise) sounds(name string, now time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	held := name == n.name && now.Sub(n.at) < phoneRepeat
	n.name, n.at = name, now
	return !held
}

// pressNoise is heard at each press on a remote.
func (l *Launcher) pressNoise() {
	l.mu.Lock()
	volume := l.cfg.Noise()
	l.mu.Unlock()
	fart.Play(volume)
}

func pressKey(key remote.Key, held time.Duration) error {
	if err := keyboard.Send(key, true); err != nil {
		return err
	}
	time.Sleep(held)
	return keyboard.Send(key, false)
}

// phoneSpeak is the microphone button, with the sound of the phone.
func (l *Launcher) phoneSpeak(m *phone.Microphone) {
	l.mu.Lock()
	busy := l.heard.Status != "" || l.spoken != nil
	if !busy {
		l.spoken = m
	}
	l.mu.Unlock()
	if busy || l.updating() {
		l.dropSpoken(m)
		m.Finish("", string(voice.Busy))
		return
	}
	l.VoiceButton()
	time.AfterFunc(pickUp, func() {
		if l.dropSpoken(m) {
			m.Finish("", string(voice.Busy))
		}
	})
}

// dropSpoken reports whether nobody had listened to m.
func (l *Launcher) dropSpoken(m *phone.Microphone) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.spoken != m {
		return false
	}
	l.spoken = nil
	return true
}

// Typing is called by the page: whether it has a line to fill, and with what.
func (l *Launcher) Typing(active bool, value string, address bool) {
	line := phone.Line{Mode: phone.ModeOrder}
	if active {
		line = phone.Line{Mode: phone.ModeLine, Value: value, Address: address}
	}
	l.mu.Lock()
	l.line = line
	l.mu.Unlock()
}

func (l *Launcher) phoneLine() phone.Line {
	if !apps.InFront() {
		return phone.Line{Mode: phone.ModeApp}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.line
}

// phoneWrite fills the line of the page, types into the application in front, or
// else obeys, as if it had been said.
func (l *Launcher) phoneWrite(text string, done bool) error {
	if l.updating() {
		return errBusy
	}
	switch l.phoneLine().Mode {
	case phone.ModeApp:
		return keyboard.Type(text)
	case phone.ModeLine:
		l.tell("text", PhoneText{text, done})
	default:
		l.mu.Lock()
		menu := l.menu.Open
		l.mu.Unlock()
		if menu {
			return errBusy
		}
		if text = strings.TrimSpace(text); done && text != "" {
			l.tell("order", l.understand(text))
		}
	}
	return nil
}

// openPhones shows how to add a phone, which needs the server and the firewall.
func (l *Launcher) openPhones() {
	l.mu.Lock()
	enabled := l.cfg.Phone.Enabled
	l.mu.Unlock()
	if !enabled {
		l.editPhones(func(p *config.Phone) { p.Enabled = true })
	}
	go l.letPhonesIn()
}

// letPhonesIn opens the firewall, then starts the server: the other way round,
// Windows would ask too. It waits for the answer of the user.
func (l *Launcher) letPhonesIn() {
	if !l.phoneMu.TryLock() {
		return // asking already
	}
	defer l.phoneMu.Unlock()
	if err := l.openFirewall(); err != nil {
		l.log.Warn("the firewall may stop phones", "error", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.phone.SetEnabled(l.cfg.Phone.Enabled) // the user may have changed their mind
}

func (l *Launcher) editPhones(edit func(*config.Phone)) {
	set := func(c *config.Launcher) error {
		edit(&c.Phone)
		return nil
	}
	l.mu.Lock()
	_ = set(&l.cfg)
	_ = l.save("phone", set) // shown as not saved
	l.mu.Unlock()
}

// UsePhoneCard makes phones connect through another network card of the PC.
func (l *Launcher) UsePhoneCard(card string) error {
	card, err := l.phone.Choose(card)
	if err != nil {
		return err
	}
	l.editPhones(func(p *config.Phone) { p.Card = card })
	go l.letPhonesIn()
	return nil
}

// ForgetPhones stops the server, and makes every phone pair again.
func (l *Launcher) ForgetPhones() error {
	l.editPhones(func(p *config.Phone) { p.Enabled = false })
	l.mu.Lock()
	l.phone.SetEnabled(l.cfg.Phone.Enabled)
	l.mu.Unlock()
	if err := l.phone.Forget(); err != nil {
		return err
	}
	return l.Show(screenSettings)
}
