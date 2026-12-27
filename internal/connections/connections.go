// Package connections looks after the Wi-Fi, Ethernet and Bluetooth of the PC, for the
// settings of the launcher. It only looks at them while a screen that shows them is open.
package connections

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"time"
)

// Screens that show something of this package. The settings only tell the state.
const (
	ScreenWiFi      = "wifi"
	ScreenEthernet  = "ethernet"
	ScreenBluetooth = "bluetooth"
	ScreenSettings  = "settings"
)

const (
	lookInterval  = 3 * time.Second
	scanInterval  = 20 * time.Second // a scan slows down what goes through the Wi-Fi
	lookTimeout   = 10 * time.Second
	switchTimeout = 15 * time.Second
	joinTimeout   = 40 * time.Second
	searchTime    = 40 * time.Second
	pairTimeout   = 90 * time.Second // there may be a code to type
)

// Status is that of a radio.
type Status string

// Status values.
const (
	StatusUnknown Status = ""        // not looked at yet
	StatusMissing Status = "missing" // the PC has none
	StatusOff     Status = "off"
	StatusBlocked Status = "blocked" // by a button of the PC, or by its administrator
	StatusOn      Status = "on"
	StatusFailed  Status = "failed" // Windows does not answer
)

// State is what the page shows. It never holds a password.
type State struct {
	WiFi      WiFi      `json:"wifi"`
	Ethernet  []Card    `json:"ethernet"` // null when the PC has none
	Bluetooth Bluetooth `json:"bluetooth"`
}

// WiFi is the state of the wireless card.
type WiFi struct {
	Status Status `json:"status"`
	// Hidden: Windows does not let programs see the networks, because location is off.
	// Those already known are still listed.
	Hidden    bool      `json:"hidden"`
	Connected bool      `json:"connected"`
	Address   string    `json:"address"` // of the PC on that network
	Networks  []Network `json:"networks"`
	Joining   string    `json:"joining"` // ID of a network
}

// Security tells what a network needs.
type Security string

// Security values.
const (
	SecurityOpen  Security = "open"
	SecurityKey   Security = "key"
	SecurityOther Security = "other" // an account, or something too old: not from here
)

// Network is a wireless network, in reach or only known.
type Network struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Signal    int      `json:"signal"` // 0-100
	Security  Security `json:"security"`
	Known     bool     `json:"known"`
	InReach   bool     `json:"inReach"`
	Connected bool     `json:"connected"`
}

// Card is a wired network card.
type Card struct {
	Name    string `json:"name"`
	Plugged bool   `json:"plugged"`
	Speed   uint64 `json:"speed"` // bits per second
	Address string `json:"address"`
}

// Bluetooth is the state of the radio and of what is around.
type Bluetooth struct {
	Status    Status   `json:"status"`
	Devices   []Device `json:"devices"` // paired
	Found     []Device `json:"found"`   // by the search
	Searching bool     `json:"searching"`
	Pairing   Pairing  `json:"pairing"`
}

// Device is known by its Bluetooth address.
type Device struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Connected bool   `json:"connected"`
}

// Pairing is the one in progress, if it has an ID.
type Pairing struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Ask  Ask    `json:"ask"`
	Code string `json:"code"`
}

// Ask is what the user has to do for a pairing.
type Ask string

// Ask values.
const (
	AskNothing Ask = ""
	AskMatch   Ask = "match" // tell whether the device shows the same code
	AskShow    Ask = "show"  // type the code on the device
	AskEnter   Ask = "enter" // type here the code of the device
)

// Answers for the page, which words them.
const (
	Done        = ""
	WrongKey    = "password"    // refused by the network
	OutOfReach  = "unreachable" // does not answer
	Refused     = "refused"     // by Windows, or by the device
	Unsupported = "unsupported"
	Busy        = "busy"
	Cancelled   = "cancelled"
	Failed      = "failed"
)

// Problem is an error that the page can word.
type Problem string

func (p Problem) Error() string { return string(p) }

// errMissing means that the PC has no such radio.
var errMissing = errors.New("no such hardware")

// wireless is a Wi-Fi card. The tests have one of their own.
type wireless interface {
	Read(ctx context.Context) (WiFi, error)
	Scan() error
	Switch(ctx context.Context, on bool) error
	Join(ctx context.Context, id, password string) error
	Leave() error
	Forget(id string) error
}

// radio is the Bluetooth of the PC, likewise.
type radio interface {
	Read(ctx context.Context) (Status, []Device, error)
	Switch(ctx context.Context, on bool) error
	// Search tells all that it has found each time, until ctx is done.
	Search(ctx context.Context, found func([]Device)) error
	// Pair calls ask at most once. For AskShow, it does not wait for the answer.
	Pair(ctx context.Context, id string, ask func(what Ask, code string) (typed string, ok bool)) error
	Forget(ctx context.Context, id string) error
}

// Service is used from any goroutine.
type Service struct {
	log     *slog.Logger
	changed func()
	screen  func() string
	wifi    wireless
	radio   radio
	cards   func() ([]Card, error)
	wake    chan struct{}
	doing   sync.Mutex // one change at a time

	mu         sync.Mutex
	state      State
	scanned    time.Time
	stopSearch context.CancelFunc
	search     int // counts them, for one to know that it is over
	stopPair   context.CancelFunc
	answer     chan answer // while a pairing waits for the user
	logged     map[string]string
}

type answer struct {
	typed string
	ok    bool
}

// New uses the hardware of this PC, but not before Run. changed is called when State has
// something new, and screen tells the one that shows.
func New(log *slog.Logger, screen func() string, changed func()) *Service {
	return newService(log, screen, changed, &wlanCard{}, &bluetoothRadio{}, ethernetCards)
}

func newService(log *slog.Logger, screen func() string, changed func(), wifi wireless, bluetooth radio, cards func() ([]Card, error)) *Service {
	return &Service{log: log, screen: screen, changed: changed, wifi: wifi, radio: bluetooth, cards: cards, wake: make(chan struct{}, 1), logged: make(map[string]string)}
}

// State must not be modified.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Wake tells that another screen shows, or that something happened.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run looks at the hardware until ctx is done.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(lookInterval)
	defer ticker.Stop()
	for {
		s.look(ctx, s.screen())
		select {
		case <-ctx.Done():
			s.leave()
			return
		case <-ticker.C:
		case <-s.wake:
		}
	}
}

// look reads what the screen shows.
func (s *Service) look(ctx context.Context, screen string) {
	if screen != ScreenBluetooth {
		s.leave()
		s.update(func(state *State) { state.Bluetooth.Found = nil }) // they may be gone next time
	}
	ctx, cancel := context.WithTimeout(ctx, lookTimeout)
	defer cancel()
	if screen == ScreenWiFi || screen == ScreenSettings {
		s.lookWiFi(ctx, screen == ScreenWiFi)
	}
	if screen == ScreenEthernet || screen == ScreenSettings {
		cards, err := s.cards()
		s.report(ScreenEthernet, err)
		if err == nil {
			s.update(func(state *State) { state.Ethernet = cards })
		}
	}
	if screen == ScreenBluetooth || screen == ScreenSettings {
		s.lookBluetooth(ctx)
	}
}

func (s *Service) lookWiFi(ctx context.Context, scan bool) {
	wifi, err := s.wifi.Read(ctx)
	if errors.Is(err, errMissing) {
		wifi, err = WiFi{Status: StatusMissing}, nil
	}
	s.report(ScreenWiFi, err)
	if err != nil {
		wifi = WiFi{Status: StatusFailed}
	}
	s.update(func(state *State) {
		wifi.Joining = state.WiFi.Joining
		state.WiFi = wifi
	})
	s.mu.Lock()
	scan = scan && wifi.Status == StatusOn && !wifi.Hidden && time.Since(s.scanned) >= scanInterval
	if scan {
		s.scanned = time.Now()
	}
	s.mu.Unlock()
	if scan {
		s.report("scan", s.wifi.Scan())
	}
}

func (s *Service) lookBluetooth(ctx context.Context) {
	status, devices, err := s.radio.Read(ctx)
	if errors.Is(err, errMissing) {
		status, err = StatusMissing, nil
	}
	s.report(ScreenBluetooth, err)
	if err != nil {
		status = StatusFailed
	}
	s.update(func(state *State) {
		b := &state.Bluetooth
		b.Status, b.Devices = status, devices
		b.Found = without(b.Found, devices)
	})
}

// without returns the devices of a list that the other one does not have.
func without(list, other []Device) []Device {
	var left []Device
	for _, device := range list {
		if !slices.ContainsFunc(other, func(d Device) bool { return d.ID == device.ID }) {
			left = append(left, device)
		}
	}
	return left
}

// update changes the state, and tells the page if it is different.
func (s *Service) update(change func(*State)) {
	s.mu.Lock()
	next := s.state
	change(&next)
	same := reflect.DeepEqual(s.state, next)
	s.state = next
	s.mu.Unlock()
	if !same {
		s.changed()
	}
}

// report writes an error in the log once, not every few seconds.
func (s *Service) report(what string, err error) {
	text := ""
	if err != nil {
		text = err.Error()
	}
	s.mu.Lock()
	known := s.logged[what] == text
	s.logged[what] = text
	s.mu.Unlock()
	if err != nil && !known {
		s.log.Warn("cannot look at the connections", "what", what, "error", err)
	}
}

// change does one thing at a time, and words how it went. Nothing that the user typed may
// be in an error, which goes to the log.
func (s *Service) change(what string, timeout time.Duration, do func(ctx context.Context) error) string {
	if !s.doing.TryLock() {
		return Busy
	}
	defer s.doing.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := do(ctx)
	s.Wake()
	var problem Problem
	switch {
	case err == nil:
		s.log.Info("connection changed", "what", what)
		return Done
	case errors.As(err, &problem):
		s.log.Info("connection not changed", "what", what, "answer", string(problem))
		return string(problem)
	case errors.Is(err, context.DeadlineExceeded):
		s.log.Warn("connection not changed", "what", what, "error", err)
		return OutOfReach
	}
	s.log.Warn("connection not changed", "what", what, "error", err)
	return Failed
}

// SwitchWiFi turns the Wi-Fi on or off.
func (s *Service) SwitchWiFi(on bool) string {
	return s.change("Wi-Fi switch", switchTimeout, func(ctx context.Context) error {
		err := s.wifi.Switch(ctx, on)
		if err == nil {
			s.mu.Lock()
			s.scanned = time.Time{}
			s.mu.Unlock()
			s.lookWiFi(ctx, false) // for the switch to move at once
		}
		return err
	})
}

// JoinWiFi connects to a network. The password is only for one that has none yet, or
// whose own was refused.
func (s *Service) JoinWiFi(id, password string) string {
	return s.change("Wi-Fi network", joinTimeout, func(ctx context.Context) error {
		s.update(func(state *State) { state.WiFi.Joining = id })
		defer s.update(func(state *State) { state.WiFi.Joining = "" })
		err := s.wifi.Join(ctx, id, password)
		look, cancel := context.WithTimeout(context.WithoutCancel(ctx), lookTimeout)
		defer cancel()
		s.lookWiFi(look, false)
		return err
	})
}

// LeaveWiFi disconnects from the network in use.
func (s *Service) LeaveWiFi() string {
	return s.change("Wi-Fi disconnected", switchTimeout, func(ctx context.Context) error {
		err := s.wifi.Leave()
		s.lookWiFi(ctx, false)
		return err
	})
}

// ForgetWiFi removes a known network, with its password.
func (s *Service) ForgetWiFi(id string) string {
	return s.change("Wi-Fi network forgotten", switchTimeout, func(ctx context.Context) error {
		err := s.wifi.Forget(id)
		s.lookWiFi(ctx, false)
		return err
	})
}

// SwitchBluetooth turns the Bluetooth on or off.
func (s *Service) SwitchBluetooth(on bool) string {
	return s.change("Bluetooth switch", switchTimeout, func(ctx context.Context) error {
		if !on {
			s.leave()
		}
		err := s.radio.Switch(ctx, on)
		if err == nil {
			s.lookBluetooth(ctx)
		}
		return err
	})
}

// SearchBluetooth looks for devices to pair, for a while. State has them as they come.
func (s *Service) SearchBluetooth() {
	ctx, cancel := context.WithTimeout(context.Background(), searchTime)
	s.mu.Lock()
	if s.stopSearch != nil || s.state.Bluetooth.Status != StatusOn {
		s.mu.Unlock()
		cancel()
		return
	}
	s.search++
	search := s.search
	s.stopSearch = cancel
	s.mu.Unlock()
	s.update(func(state *State) { state.Bluetooth.Searching, state.Bluetooth.Found = true, nil })
	go func() {
		defer cancel()
		err := s.radio.Search(ctx, func(found []Device) {
			s.update(func(state *State) {
				if s.search == search && s.stopSearch != nil {
					state.Bluetooth.Found = without(found, state.Bluetooth.Devices)
				}
			})
		})
		if ctx.Err() == nil {
			s.report("search", err)
		}
		s.update(func(state *State) {
			if s.search == search {
				s.stopSearch = nil
				state.Bluetooth.Searching = false
			}
		})
	}()
}

// PairBluetooth adds a device that the search has found. State tells what the user has to
// do meanwhile, which AnswerPairing ends.
func (s *Service) PairBluetooth(id string) string {
	return s.change("Bluetooth pairing", pairTimeout, func(ctx context.Context) error {
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		s.mu.Lock()
		at := slices.IndexFunc(s.state.Bluetooth.Found, func(d Device) bool { return d.ID == id })
		if at < 0 {
			s.mu.Unlock()
			return Problem(OutOfReach)
		}
		device := s.state.Bluetooth.Found[at]
		if s.stopSearch != nil {
			s.stopSearch() // both at once fail more often
		}
		answers := make(chan answer, 1)
		s.stopPair, s.answer = cancel, answers
		s.mu.Unlock()
		s.update(func(state *State) { state.Bluetooth.Pairing = Pairing{ID: id, Name: device.Name} })
		defer func() {
			s.mu.Lock()
			s.stopPair, s.answer = nil, nil
			s.mu.Unlock()
			s.update(func(state *State) { state.Bluetooth.Pairing = Pairing{} })
		}()

		err := s.radio.Pair(ctx, id, func(what Ask, code string) (string, bool) {
			s.update(func(state *State) {
				state.Bluetooth.Pairing.Ask, state.Bluetooth.Pairing.Code = what, code
			})
			if what == AskShow {
				return "", true
			}
			select {
			case a := <-answers:
				// The device may take its time.
				s.update(func(state *State) {
					state.Bluetooth.Pairing.Ask, state.Bluetooth.Pairing.Code = AskNothing, ""
				})
				return a.typed, a.ok
			case <-ctx.Done():
				return "", false
			}
		})
		if errors.Is(ctx.Err(), context.Canceled) && err != nil {
			return Problem(Cancelled)
		}
		if err != nil {
			return err
		}
		look, stop := context.WithTimeout(context.WithoutCancel(ctx), lookTimeout)
		defer stop()
		s.lookBluetooth(look)
		return nil
	})
}

// AnswerPairing tells whether the codes match, or gives the one that was typed. Without
// ok, the pairing stops.
func (s *Service) AnswerPairing(typed string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.answer == nil {
		return
	}
	if !ok {
		s.stopPair()
		return
	}
	select {
	case s.answer <- answer{typed, true}:
	default: // answered already
	}
}

// ForgetBluetooth removes a paired device.
func (s *Service) ForgetBluetooth(id string) string {
	return s.change("Bluetooth device forgotten", switchTimeout, func(ctx context.Context) error {
		err := s.radio.Forget(ctx, id)
		s.lookBluetooth(ctx)
		return err
	})
}

// leave stops what only matters on the screen of the Bluetooth.
func (s *Service) leave() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopSearch != nil {
		s.stopSearch()
	}
	if s.stopPair != nil {
		s.stopPair()
	}
}
