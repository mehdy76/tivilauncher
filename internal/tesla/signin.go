package tesla

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// backTo is written in the application made at Tesla: it never changes.
	backAt   = "127.0.0.1:47391"
	backTo   = "http://localhost:47391/callback"
	signTime = 15 * time.Minute
)

const signedPage = `<!doctype html><meta charset="utf-8"><title>TiviLauncher</title>
<body style="font:28px sans-serif;text-align:center;padding-top:20vh">
<p>C’est fait : fermez cette page et revenez à TiviLauncher.</p><p>Done: close this page and go back to TiviLauncher.</p>`

// begin checks what was set up, and gives the page of Tesla to open, or why there is none.
// With here, the page opens in the browser of this PC, and its answer comes by itself. A
// phone cannot be answered there: it gives the address where it ended, see code. What comes
// after shows in the state.
func (s *Service) begin(ctx context.Context, here bool) (address, problem string, err error) {
	s.stopSigning()
	k := s.current()
	if k.Domain == "" || k.Client == "" || k.ClientSecret == "" || len(k.Key) == 0 {
		return "", notReady, nil
	}
	for _, check := range []func() error{
		func() error { return s.client.showsKey(ctx, k) },
		func() error { return s.client.register(ctx, k, europe) },
	} {
		if err := check(); err != nil {
			s.host.Log.Warn("cannot sign in to Tesla", "error", err)
			return "", reasonOf(err), ctx.Err()
		}
	}
	secret := rand.Text()
	codes := make(chan string, 1)
	server := &http.Server{Handler: callback(secret, codes), ReadHeaderTimeout: 10 * time.Second}
	if here {
		listener, err := new(net.ListenConfig).Listen(ctx, "tcp", backAt)
		if err != nil {
			return "", refused, err
		}
		go func() { _ = server.Serve(listener) }()
	}

	s.mu.Lock()
	waiting, cancel := context.WithTimeout(s.ctx, signTime)
	s.signer++
	turn := s.signer
	s.signing, s.problem = cancel, ""
	s.state, s.codes = secret, codes
	s.mu.Unlock()
	go func() {
		defer cancel()
		problem := ""
		select {
		case code := <-codes:
			if code == "" {
				problem = refused
				break
			}
			if err := s.finish(waiting, k, code); err != nil && waiting.Err() == nil {
				s.host.Log.Warn("cannot sign in to Tesla", "error", err)
				problem = reasonOf(err)
			}
		case <-waiting.Done():
		}
		// Time for the browser to get its page.
		last, done := context.WithTimeout(context.WithoutCancel(waiting), 2*time.Second)
		defer done()
		_ = server.Shutdown(last)
		s.set(func() {
			if s.signer == turn {
				s.signing = nil
				if problem != "" {
					s.problem = problem
				}
			}
		})
	}()
	s.host.Changed()
	return authorizeAt + "?" + url.Values{
		"response_type": {"code"}, "client_id": {k.Client}, "redirect_uri": {backTo}, "scope": {scopes}, "state": {secret}, "prompt": {"login"},
	}.Encode(), "", nil
}

func (s *Service) signIn(ctx context.Context) (string, error) {
	address, problem, err := s.begin(ctx, true)
	if err != nil || problem != "" {
		return problem, err
	}
	if err := s.open(address); err != nil {
		s.stopSigning()
		return refused, err
	}
	return "", nil
}

// Page is where a phone signs in, or why it cannot.
type Page struct {
	URL     string `json:"url"`
	Problem string `json:"problem"`
}

func (s *Service) signInHere(ctx context.Context) (Page, error) {
	address, problem, err := s.begin(ctx, false)
	return Page{address, problem}, err
}

// code takes the address where the browser of a phone ended.
func (s *Service) code(address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return badValue
	}
	s.mu.Lock()
	secret, codes, signing := s.state, s.codes, s.signing != nil
	s.mu.Unlock()
	if !signing {
		return notReady
	}
	q := u.Query()
	if q.Get("code") == "" || !sameState(q.Get("state"), secret) {
		return badValue
	}
	select {
	case codes <- q.Get("code"):
	default:
	}
	return ""
}

func sameState(given, secret string) bool {
	return subtle.ConstantTimeCompare([]byte(given), []byte(secret)) == 1
}

// callback takes the code that the page of Tesla sends back, once.
func callback(secret string, codes chan<- string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if !sameState(q.Get("state"), secret) {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		select {
		case codes <- q.Get("code"): // "" when the user refused
		default:
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = w.Write([]byte(signedPage))
	})
	return mux
}

func (s *Service) stopSigning() {
	s.mu.Lock()
	cancel := s.signing
	s.signing = nil
	s.signer++
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		s.host.Changed()
	}
}

// finish turns the code into the account and its cars.
func (s *Service) finish(ctx context.Context, k kept, code string) error {
	t, _, err := s.client.token(ctx, url.Values{
		"grant_type": {"authorization_code"}, "client_id": {k.Client}, "client_secret": {k.ClientSecret},
		"code": {code}, "audience": {europe}, "redirect_uri": {backTo},
	})
	if err != nil {
		return failure{badClient, err}
	}
	if t.Refresh == "" {
		return failed(refused, "no refresh token")
	}
	base, err := s.client.region(ctx, europe, t.Access)
	if err != nil {
		return err
	}
	if base != europe {
		if err := s.client.register(ctx, k, base); err != nil {
			return err
		}
	}
	cars, err := s.client.cars(ctx, base, t.Access)
	if err != nil {
		return err
	}
	if len(cars) == 0 {
		return failure{"nocar", errors.New("the account has no car")}
	}
	s.tokens.Lock()
	defer s.tokens.Unlock()
	if ctx.Err() != nil { // given up meanwhile
		return ctx.Err()
	}
	s.change(func(now *kept) {
		now.signOut()
		now.Base, now.Refresh, now.Cars, now.VIN = base, t.Refresh, cars, cars[0].VIN
		s.access, s.until = t.Access, time.Now().Add(time.Duration(t.Expires)*time.Second-early)
		s.asleep, s.live, s.cached = false, time.Time{}, time.Time{}
	})
	return nil
}
