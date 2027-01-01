// Package phone lets a phone be a remote, a keyboard and a microphone. It serves
// a page to the local network, over HTTPS: browsers give the microphone to no
// other. Nothing listens until the user asks for it.
package phone

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"tivilauncher/internal/module"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/secret"
)

const (
	checkInterval = 5 * time.Second
)

// Status of the server.
type Status string

// The statuses are a closed set.
const (
	Off      Status = ""
	Starting Status = "starting" // or no network
	Ready    Status = "ready"
	Failed   Status = "failed" // the port is taken
)

// State is what the pairing screen shows.
type State struct {
	Status  Status `json:"status"`
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`    // with the code
	Site    string `json:"site"`   // to type by hand
	Code    string `json:"code"`   // empty when no phone may be added
	Paired  bool   `json:"paired"` // one was since the screen opened
	// Addresses are those to choose from.
	Addresses []Address `json:"addresses"`
}

// Modes of a Line.
const (
	ModeLine  = "line"  // the launcher has a line to fill
	ModeOrder = "order" // it has none: a text is an order, or a question
	ModeApp   = "app"   // another application is in front, and tells nothing
)

// Line is what writing on the phone does.
type Line struct {
	Mode    string `json:"mode"`
	Value   string `json:"value"`
	Address bool   `json:"address"`
}

// Host is the launcher. No function may be nil.
type Host struct {
	Press func(name string) error // one of Keys
	Mouse func(Mouse) error
	// Play is what the players do, in order. Game is what the TV plays, as JSON.
	Play func(Play) error
	Game func() any
	// Speak listens to a sentence, and calls Finish in the end.
	Speak func(*Microphone)
	Line  func() Line
	// Write replaces the line, or types into the application. With done, the
	// line is finished.
	Write   func(text string, done bool) error
	Changed func() // the state did
	// Show is what there is to see and to choose, as JSON. module is the one that the
	// phone looks at, or "".
	Show func(module string) any
	// Do carries out an action that is not a key. The launcher checks its name.
	Do func(ctx context.Context, name string, argument json.RawMessage) (any, error)
	// Picture gives the address of a picture that only the PC may reach, or "".
	Picture func(id string) string
	// Give and Take are those of module.Exchanger.
	Give func(ctx context.Context, ticket string) (*os.File, error)
	Take func(ctx context.Context, sent module.Sent) (any, error)
}

// Service is the server and the phones that may use it.
type Service struct {
	host        Host
	log         *slog.Logger
	certificate string
	tokenFile   secret.File
	kick        chan struct{}

	mu        sync.Mutex
	enabled   bool
	card      string // chosen by the user, empty for the usual one
	usual     string // address used without a choice
	addresses []Address
	status    Status
	address   string // host and port
	code      string
	failures  int
	paired    bool
	token     string // of all the phones
	speaking  *Microphone

	table table
}

// New prepares a service. Nothing listens before Run. The card is the network
// card to use, empty for the one of the default route.
func New(dir string, enabled bool, card string, host Host, log *slog.Logger) *Service {
	return &Service{
		host: host, log: log, enabled: enabled, card: card, kick: make(chan struct{}, 1),
		certificate: filepath.Join(dir, "phone.cert"), tokenFile: secret.File(filepath.Join(dir, "phone.token")),
	}
}

// State returns what to show.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := State{Status: s.status, Enabled: s.enabled, Code: s.code, Paired: s.paired, Addresses: slices.Clone(s.addresses)}
	if s.enabled && state.Status == Off {
		state.Status = Starting
	}
	if s.address != "" {
		state.Site = "https://" + s.address
		state.URL = state.Site + "/#" + s.code
	}
	return state
}

// SetEnabled starts or stops the server, soon.
func (s *Service) SetEnabled(enabled bool) {
	s.mu.Lock()
	s.enabled = enabled
	s.mu.Unlock()
	s.wake()
}

// Choose moves the server to another network card, soon. It returns what to give
// to New next time: nothing for the usual card, for the choice to follow it.
func (s *Service) Choose(card string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.addresses, func(a Address) bool { return a.Card == card })
	if i < 0 {
		return "", errors.New("unknown network card")
	}
	if s.card = card; s.addresses[i].IP == s.usual {
		s.card = ""
	}
	s.wake()
	return s.card, nil
}

func (s *Service) wake() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// AllowPairing gives a code to add a phone, valid until it is called with false.
func (s *Service) AllowPairing(allow bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.code, s.failures, s.paired = "", 0, false
	if allow {
		s.code = newCode()
	}
}

// Forget makes every phone pair again.
func (s *Service) Forget() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.renewToken()
}

// renewToken is called with s.mu held.
func (s *Service) renewToken() error {
	s.token = rand.Text()
	return s.tokenFile.Save([]byte(s.token))
}

func newCode() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err) // never: crypto/rand does not fail
	}
	return fmt.Sprintf("%06d", n)
}

// loadToken keeps the phones already paired.
func (s *Service) loadToken() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.tokenFile.Load()
	if err != nil {
		s.log.Warn("the paired phones are forgotten", "error", err)
	}
	if s.token = string(saved); s.token != "" {
		return nil
	}
	return s.renewToken()
}

// Run serves the page while enabled, until ctx ends. It follows the address of
// the PC, which may change.
func (s *Service) Run(ctx context.Context) {
	if err := s.loadToken(); err != nil {
		s.log.Error("paired phones will be forgotten", "error", err)
	}
	var server *http.Server
	var serving string
	stop := func() {
		if server != nil {
			_ = server.Close()
		}
		server, serving = nil, ""
	}
	defer stop()
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for {
		s.mu.Lock()
		enabled := s.enabled
		s.mu.Unlock()
		ip := ""
		if enabled {
			ip = s.lookUp()
		}
		switch {
		case !enabled:
			stop()
			s.setStatus(Off, "")
		case ip == "":
			stop()
			s.setStatus(Starting, "")
		case ip != serving:
			stop()
			next, err := s.serve(ip)
			if err != nil {
				s.log.Error("no phone can connect", "error", err)
				s.setStatus(Failed, "")
				break
			}
			server, serving = next, ip
			s.setStatus(Ready, net.JoinHostPort(ip, strconv.Itoa(programs.PhonePort)))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.kick:
		}
	}
}

// lookUp returns the address to serve, and tells when there are others.
func (s *Service) lookUp() string {
	found, usual := addresses(), usualAddress()
	s.mu.Lock()
	ip := use(found, s.card, usual)
	changed := !slices.Equal(found, s.addresses)
	s.addresses, s.usual = found, usual
	s.mu.Unlock()
	if changed {
		s.host.Changed()
	}
	return ip
}

func (s *Service) setStatus(status Status, address string) {
	s.mu.Lock()
	changed := s.status != status || s.address != address
	s.status, s.address = status, address
	s.mu.Unlock()
	if changed {
		s.log.Info("phones", "status", status)
		s.host.Changed()
	}
}

func (s *Service) serve(ip string) (*http.Server, error) {
	cert, err := certificate(s.certificate, net.ParseIP(ip), time.Now())
	if err != nil {
		return nil, err
	}
	// Only this address, not every network the PC is on.
	address := net.JoinHostPort(ip, strconv.Itoa(programs.PhonePort))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	server := &http.Server{
		Handler:           s.handler(address),
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 5 * time.Second,
		// Phones refuse the certificate until the user accepts it.
		ErrorLog: slog.NewLogLogger(s.log.Handler(), slog.LevelDebug),
	}
	go func() { _ = server.ServeTLS(listener, "", "") }()
	return server, nil
}
