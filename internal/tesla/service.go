package tesla

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"tivilauncher/internal/module"
)

const (
	tick = 15 * time.Second
	// The live reading is paid for, and may keep the car awake.
	liveEvery = time.Minute
	liveFor   = 10 * time.Minute // after something was asked on the screen
	// The cached one never wakes the car.
	cachedEvery = 30 * time.Minute
	wakeTime    = 75 * time.Second
	wakeEvery   = 5 * time.Second
	orderTime   = 40 * time.Second
	early       = 2 * time.Minute // before a token ends
)

// State is what the page knows. Nothing in it gives access to the car.
type State struct {
	// What is set up, in order.
	Domain   string `json:"domain"`
	Client   bool   `json:"client"`
	Secret   bool   `json:"secret"`
	Key      bool   `json:"key"`
	Signing  bool   `json:"signing"` // the sign-in waits in the browser of the PC
	SignedIn bool   `json:"signedIn"`
	// Problem is why the last sign-in or reading failed, or "".
	Problem string   `json:"problem"`
	Cars    []string `json:"cars"` // their names
	Chosen  int      `json:"chosen"`
	// Car is what it last told, null before. Asleep tells that it was not asked just now.
	Car    *Car   `json:"car"`
	Asleep bool   `json:"asleep"`
	Busy   string `json:"busy"` // "waking", "sending", "reading" or ""
}

// Service follows one car.
type Service struct {
	host   module.Host
	client client
	drive  func(ctx context.Context, k kept, token string, o order) error
	open   func(address string) error
	folder func() (string, error) // where the key to publish goes
	pause  time.Duration          // between two looks at a car that wakes up

	asking sync.Mutex // one thing at a time with the car
	tokens sync.Mutex // a refresh token is used once

	mu      sync.Mutex
	kept    kept
	access  string
	until   time.Time
	signing context.CancelFunc // ends the sign-in that waits
	signer  int
	state   string // that Tesla gives back with the code
	codes   chan<- string
	problem string
	asleep  bool
	busy    string
	used    time.Time // when something was last asked on the screen
	live    time.Time // the last live reading, good or not
	cached  time.Time
	ctx     context.Context // of Run
}

func newService(host module.Host) *Service {
	s := &Service{host: host, client: newClient(nil), drive: newDriver().send, open: openOnPC, folder: desktop, pause: wakeEvery, ctx: context.Background()}
	data, err := host.Secret.Load()
	if err == nil && data != nil {
		err = json.Unmarshal(data, &s.kept)
	}
	if err != nil {
		s.kept = kept{}
		host.Log.Error("what the Tesla module keeps cannot be read", "error", err)
	}
	return s
}

// State implements module.Service.
func (s *Service) State() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.kept
	state := State{
		Domain: k.Domain, Client: k.Client != "", Secret: k.ClientSecret != "", Key: len(k.Key) > 0, Signing: s.signing != nil, SignedIn: k.signedIn(),
		Problem: s.problem, Cars: []string{}, Car: k.Car, Asleep: s.asleep, Busy: s.busy,
	}
	for i, car := range k.Cars {
		state.Cars = append(state.Cars, car.Name)
		if car.VIN == k.VIN {
			state.Chosen = i
		}
	}
	return state
}

// Run reads the car from time to time.
func (s *Service) Run(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.mu.Unlock()
	for {
		s.follow(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(tick):
		}
	}
}

func (s *Service) follow(ctx context.Context) {
	shown, home := s.host.Shown(), s.host.AtHome()
	s.mu.Lock()
	now := time.Now()
	k, stopped := s.kept, s.problem == signInAgain
	live := shown && now.Sub(s.used) < liveFor && now.Sub(s.live) >= liveEvery && !s.asleep
	cached := (home || shown) && now.Sub(s.cached) >= cachedEvery && now.Sub(s.live) >= cachedEvery
	s.mu.Unlock()
	if !k.signedIn() || stopped || !live && !cached {
		return
	}
	if !s.asking.TryLock() { // what is asked there reads it too
		return
	}
	defer s.asking.Unlock()
	_ = s.look(ctx, live) // the state tells what went wrong
}

// change keeps something new. It is still used when it cannot be saved.
func (s *Service) change(apply func(k *kept)) {
	s.mu.Lock()
	apply(&s.kept)
	data, err := json.Marshal(s.kept)
	if err == nil {
		err = s.host.Secret.Save(data)
	}
	s.mu.Unlock()
	if err != nil {
		s.host.Log.Error("cannot keep what is about the Tesla", "error", err)
	}
	s.host.Changed()
}

func (s *Service) current() kept {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.kept
}

func (s *Service) set(apply func()) {
	s.mu.Lock()
	apply()
	s.mu.Unlock()
	s.host.Changed()
}

// token gives one that is still good.
func (s *Service) token(ctx context.Context) (string, error) {
	s.tokens.Lock()
	defer s.tokens.Unlock()
	s.mu.Lock()
	k, access, until := s.kept, s.access, s.until
	s.mu.Unlock()
	if access != "" && time.Now().Before(until) {
		return access, nil
	}
	if k.Refresh == "" {
		return "", failed(signInAgain, "not signed in")
	}
	t, status, err := s.client.token(ctx, url.Values{"grant_type": {"refresh_token"}, "client_id": {k.Client}, "refresh_token": {k.Refresh}})
	if err != nil {
		if status == 400 || status == 401 {
			return "", failure{signInAgain, err}
		}
		return "", err
	}
	s.change(func(now *kept) {
		if now.Refresh != k.Refresh { // signed out meanwhile
			return
		}
		if t.Refresh != "" {
			now.Refresh = t.Refresh
		}
		s.access, s.until = t.Access, time.Now().Add(time.Duration(t.Expires)*time.Second-early)
	})
	return t.Access, nil
}

// look reads the car, the cached state when it sleeps. It needs s.asking.
func (s *Service) look(ctx context.Context, live bool) error {
	token, err := s.token(ctx)
	k := s.current()
	var car *Car
	asleep := false
	if err == nil && live {
		car, err = s.client.read(ctx, k, token, false)
		asleep = reasonOf(err) == isAsleep
	}
	if err == nil && !live || asleep {
		var cachedErr error
		if car, cachedErr = s.client.read(ctx, k, token, true); cachedErr != nil {
			car = nil
			if !live {
				err = cachedErr
			}
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !live && reasonOf(err) == refused { // a car without a cached state: this does not wake it either
		return s.look(ctx, true)
	}
	if err != nil && !asleep {
		s.host.Log.Warn("the Tesla was not read", "live", live, "error", err)
	}
	s.mu.Lock()
	if live {
		s.live, s.asleep = time.Now(), asleep
	}
	s.cached = time.Now()
	switch reason := reasonOf(err); {
	case err == nil || asleep:
		s.problem = ""
	case live || reason == signInAgain:
		s.problem = reason
	}
	s.mu.Unlock()
	s.change(func(now *kept) {
		if car != nil && now.VIN == k.VIN && (now.Car == nil || !car.At.Before(now.Car.At)) {
			now.Car = car
		}
	})
	if asleep {
		return nil
	}
	return err
}

// with does something with the car, and tells the page meanwhile.
func (s *Service) with(ctx context.Context, doing string, do func(ctx context.Context, k kept) error) (string, error) {
	if !s.current().signedIn() {
		return notReady, nil
	}
	s.asking.Lock()
	defer s.asking.Unlock()
	s.set(func() { s.busy, s.used = doing, time.Now() })
	defer s.set(func() { s.busy = "" })
	err := do(ctx, s.current())
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		s.host.Log.Warn("the Tesla did not do it", "doing", doing, "error", err)
		if reasonOf(err) == signInAgain {
			s.set(func() { s.problem = signInAgain })
		}
	}
	return reasonOf(err), nil
}

func (s *Service) wake(ctx context.Context, k kept) error {
	token, err := s.token(ctx)
	if err != nil {
		return err
	}
	s.set(func() { s.busy = "waking" })
	ctx, cancel := context.WithTimeout(ctx, wakeTime)
	defer cancel()
	if err := s.client.wake(ctx, k, token, s.pause); err != nil {
		return err
	}
	s.set(func() { s.asleep = false })
	return nil
}

// command sends an order, after waking the car if it sleeps.
func (s *Service) command(ctx context.Context, o order) (string, error) {
	return s.with(ctx, "sending", func(ctx context.Context, k kept) error {
		send := func() error {
			token, err := s.token(ctx)
			if err != nil {
				return err
			}
			s.set(func() { s.busy = "sending" })
			ctx, cancel := context.WithTimeout(ctx, orderTime)
			defer cancel()
			return s.drive(ctx, k, token, o)
		}
		s.mu.Lock()
		asleep := s.asleep
		s.mu.Unlock()
		err := failed(isAsleep, "known to sleep")
		if !asleep { // a refusal is paid for too
			err = send()
		}
		if reasonOf(err) == isAsleep {
			if err = s.wake(ctx, k); err == nil {
				err = send()
			}
		}
		if err != nil {
			return err
		}
		s.change(func(now *kept) {
			if now.VIN == k.VIN && now.Car != nil {
				now.Car = o.applied(*now.Car)
			}
		})
		return nil
	})
}

// applied is the car once it has done what was asked, until it is read again.
func (o order) applied(car Car) *Car {
	if o.climate != nil {
		car.Climate = *o.climate
	}
	if o.target != nil {
		car.Target = *o.target
	}
	for _, seat := range []struct {
		level *int
		of    *int
	}{{o.driver, &car.Driver}, {o.passenger, &car.Passenger}, {o.rear, &car.Rear}} {
		if seat.level != nil {
			*seat.of = *seat.level
		}
	}
	return &car
}

// Call implements module.Service. Most methods answer "", or why it was not done.
func (s *Service) Call(ctx context.Context, method string, argument json.RawMessage) (any, error) {
	var a struct {
		Field, Value            string
		Wake                    bool
		Index                   int
		Climate                 *bool
		Target                  *float64
		Driver, Passenger, Rear *int
	}
	if err := json.Unmarshal(argument, &a); err != nil {
		return nil, errors.New("tesla: unreadable argument") // it may hold the secret
	}
	switch method {
	case "set":
		return s.write(a.Field, a.Value), nil
	case "key":
		return s.publishKey()
	case "signin":
		return s.signIn(ctx)
	case "signinhere":
		return s.signInHere(ctx)
	case "code":
		return s.code(a.Value), nil
	case "publickey":
		if err := s.makeKey(); err != nil {
			return "", err
		}
		data, err := s.current().publicPEM()
		return string(data), err
	case "cancel":
		s.stopSigning()
		return "", nil
	case "choose":
		s.choose(a.Index)
		return "", nil
	case "forget":
		return "", s.forget()
	case "refresh":
		return s.with(ctx, "reading", func(ctx context.Context, k kept) error {
			if a.Wake {
				if err := s.wake(ctx, k); err != nil {
					return err
				}
				s.set(func() { s.busy = "reading" })
			}
			return s.look(ctx, true)
		})
	case "command":
		o := order{a.Climate, a.Target, a.Driver, a.Passenger, a.Rear}
		if !s.sane(&o) {
			return badValue, nil
		}
		return s.command(ctx, o)
	}
	return nil, fmt.Errorf("tesla: unknown method %q", method)
}

// sane checks an order, and adds the climate that heated seats need.
func (s *Service) sane(o *order) bool {
	low, high, on := float64(usualMin), float64(usualMax), false
	if car := s.current().Car; car != nil {
		low, high, on = car.Min, car.Max, car.Climate
	}
	if o.target != nil && !(*o.target >= low && *o.target <= high) {
		return false
	}
	heats, any := false, o.climate != nil || o.target != nil
	for _, seat := range []*int{o.driver, o.passenger, o.rear} {
		if seat == nil {
			continue
		}
		if *seat < 0 || *seat > 3 {
			return false
		}
		any = true
		heats = heats || *seat > 0
	}
	if heats && !on && o.climate == nil {
		yes := true
		o.climate = &yes
	}
	return any
}

func (s *Service) write(field, value string) string {
	value = strings.TrimSpace(value)
	switch field {
	case "domain":
		if value = domainOf(value); value == "" {
			return badValue
		}
	case "client", "secret":
		if !goodCode.MatchString(value) {
			return badValue
		}
	default:
		return badValue
	}
	s.stopSigning()
	s.change(func(k *kept) {
		target := map[string]*string{"domain": &k.Domain, "client": &k.Client, "secret": &k.ClientSecret}[field]
		if *target == value {
			return
		}
		*target = value
		s.problem = ""
		if field != "secret" { // the account was given to the former ones
			k.signOut()
			s.access = ""
		}
	})
	return ""
}

// makeKey makes the key, once.
func (s *Service) makeKey() error {
	if len(s.current().Key) > 0 {
		return nil
	}
	key, err := newKey()
	if err != nil {
		return err
	}
	s.change(func(k *kept) {
		if len(k.Key) == 0 {
			k.Key = key
		}
	})
	return nil
}

// publishKey puts the public half of the key in a file for the user to publish. It
// answers where.
func (s *Service) publishKey() (string, error) {
	if err := s.makeKey(); err != nil {
		return "", err
	}
	data, err := s.current().publicPEM()
	if err != nil {
		return "", err
	}
	folder, err := s.folder()
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, filepath.Base(filepath.FromSlash(keyPath)))
	return path, os.WriteFile(path, data, 0o600)
}

func (s *Service) choose(i int) {
	s.asking.Lock()
	defer s.asking.Unlock()
	s.change(func(k *kept) {
		if i < 0 || i >= len(k.Cars) || k.Cars[i].VIN == k.VIN {
			return
		}
		k.VIN, k.Car = k.Cars[i].VIN, nil
		s.asleep, s.live, s.cached = false, time.Time{}, time.Time{}
	})
}

// forget erases everything, the key included: the car keeps it in its list, of no use.
func (s *Service) forget() error {
	s.stopSigning()
	s.asking.Lock()
	defer s.asking.Unlock()
	s.tokens.Lock()
	defer s.tokens.Unlock()
	if err := s.host.Secret.Delete(); err != nil {
		return err
	}
	s.set(func() {
		s.kept, s.access, s.problem, s.asleep = kept{}, "", "", false
	})
	return nil
}

// Tool implements module.Service: the page tells the assistant the battery itself.
func (s *Service) Tool(string) module.Tool { return module.Tool{} }
