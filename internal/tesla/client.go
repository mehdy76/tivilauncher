package tesla

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	authorizeAt = "https://auth.tesla.com/oauth2/v3/authorize"
	tokenAt     = "https://fleet-auth.prd.vn.cloud.tesla.com/oauth2/v3/token" //nolint:gosec // an address
	europe      = "https://fleet-api.prd.eu.vn.cloud.tesla.com"
	keyPath     = "/.well-known/appspecific/com.tesla.3p.public-key.pem"
	scopes      = "openid offline_access vehicle_device_data vehicle_cmds"
	maxBody     = 2 << 20
	timeout     = 30 * time.Second
)

// Why something was not done, for the page.
const (
	badValue    = "invalid"
	notReady    = "missing"  // a step of the setup comes before
	badKeyFile  = "keyfile"  // the domain does not show our public key
	badClient   = "client"   // the identifier or its secret
	badDomain   = "domain"   // Tesla does not take it
	signInAgain = "signin"   // the account has to sign in
	notPaired   = "unpaired" // the car does not know our key
	isAsleep    = "asleep"
	noAnswer    = "offline"
	overLimit   = "limit" // of what the account of Tesla allows
	refused     = "failed"
)

// failure is an error with a reason for the page.
type failure struct {
	reason string
	err    error
}

func (f failure) Error() string { return f.reason + ": " + f.err.Error() }
func (f failure) Unwrap() error { return f.err }

func failed(reason, format string, args ...any) error {
	return failure{reason, fmt.Errorf(format, args...)}
}

// reasonOf is "" without an error.
func reasonOf(err error) string {
	var f failure
	switch {
	case err == nil:
		return ""
	case errors.As(err, &f):
		return f.reason
	}
	return refused
}

// client speaks to the servers of Tesla.
type client struct{ http *http.Client }

func newClient(transport http.RoundTripper) client {
	return client{&http.Client{Timeout: timeout, Transport: transport,
		// Tokens must not follow.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// do reads the answer into answer, if any. The body of a failure may hold what was sent:
// only its status is told.
func (c client) do(request *http.Request, answer any) (status int, err error) {
	request.Header.Set("Accept", "application/json")
	response, err := c.http.Do(request) //nolint:gosec // to Tesla, or the domain that the user wrote
	if err != nil {
		return 0, failure{noAnswer, err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return 0, failure{noAnswer, err}
	}
	at := request.URL.Host + request.URL.Path
	if response.StatusCode != http.StatusOK {
		return response.StatusCode, failed(reasonFor(response.StatusCode), "%s answered %d", at, response.StatusCode)
	}
	if answer == nil {
		return response.StatusCode, nil
	}
	if err := json.Unmarshal(data, answer); err != nil {
		return response.StatusCode, failed(refused, "%s: unexpected answer", at)
	}
	return response.StatusCode, nil
}

func reasonFor(status int) string {
	switch {
	case status == http.StatusUnauthorized:
		return signInAgain
	case status == http.StatusRequestTimeout:
		return isAsleep
	case status == http.StatusTooManyRequests || status == http.StatusPaymentRequired:
		return overLimit
	case status >= 500:
		return noAnswer
	}
	return refused
}

// tokens are given by Tesla. They must never be logged.
type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int    `json:"expires_in"` // seconds
}

func (c client) token(ctx context.Context, form url.Values) (t tokens, status int, err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenAt, strings.NewReader(form.Encode()))
	if err != nil {
		return t, 0, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	status, err = c.do(request, &t)
	if err == nil && t.Access == "" {
		err = failed(refused, "no token in the answer")
	}
	return t, status, err
}

// api calls the Fleet API. Its answers are in "response".
func (c client) api(ctx context.Context, method, base, path, token string, body, answer any) (int, error) {
	var sent io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		sent = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+path, sent)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	if answer == nil {
		return c.do(request, nil)
	}
	return c.do(request, &struct {
		Response any `json:"response"`
	}{answer})
}

// register tells Tesla which domain shows our public key. It can be done again.
func (c client) register(ctx context.Context, k kept, base string) error {
	partner, status, err := c.token(ctx, url.Values{
		"grant_type": {"client_credentials"}, "client_id": {k.Client}, "client_secret": {k.ClientSecret},
		"audience": {base}, "scope": {"openid vehicle_device_data vehicle_cmds"},
	})
	if err != nil {
		if status >= 400 && status < 500 && status != http.StatusTooManyRequests {
			return failure{badClient, err}
		}
		return err
	}
	status, err = c.api(ctx, http.MethodPost, base, "/api/1/partner_accounts", partner.Access, map[string]string{"domain": k.Domain}, nil)
	if err != nil && status >= 400 && status < 500 && status != http.StatusTooManyRequests {
		return failure{badDomain, err}
	}
	return err
}

// region is where the cars of the account are.
func (c client) region(ctx context.Context, base, token string) (string, error) {
	var answer struct {
		Base string `json:"fleet_api_base_url"`
	}
	if _, err := c.api(ctx, http.MethodGet, base, "/api/1/users/region", token, nil, &answer); err != nil {
		return "", err
	}
	u, err := url.Parse(answer.Base)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Host, ".tesla.com") {
		return "", failed(refused, "unexpected region")
	}
	return "https://" + u.Host, nil
}

// showsKey tells whether the domain shows our public key, as Tesla will look for it.
func (c client) showsKey(ctx context.Context, k kept) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+k.Domain+keyPath, nil)
	if err != nil {
		return failure{badKeyFile, err}
	}
	response, err := c.http.Do(request) //nolint:gosec // to Tesla, or the domain that the user wrote
	if err != nil {
		return failure{badKeyFile, err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	ours, unknown := k.publicPEM()
	if err != nil || unknown != nil || response.StatusCode != http.StatusOK || !samePEM(data, ours) {
		return failed(badKeyFile, "the key is not at %s", request.URL)
	}
	return nil
}

func samePEM(a, b []byte) bool {
	return bytes.Equal(bytes.Join(bytes.Fields(a), nil), bytes.Join(bytes.Fields(b), nil))
}

// named is a car of the account.
type named struct {
	VIN  string `json:"vin"`
	Name string `json:"display_name"`
}

func (c client) cars(ctx context.Context, base, token string) (list []named, err error) {
	_, err = c.api(ctx, http.MethodGet, base, "/api/1/vehicles", token, nil, &list)
	return list, err
}

// Car is what it last told. Temperatures are in °C.
type Car struct {
	At       time.Time `json:"at"`
	Battery  int       `json:"battery"` // percent
	Limit    int       `json:"limit"`   // percent that the charge stops at
	Range    float64   `json:"range"`   // miles, as Tesla tells
	Miles    bool      `json:"miles"`   // the car shows them
	Charging string    `json:"charging"`
	Minutes  int       `json:"minutes"` // until the charge ends
	Inside   *float64  `json:"inside"`
	Outside  *float64  `json:"outside"`
	Climate  bool      `json:"climate"`
	Target   float64   `json:"target"`
	Min      float64   `json:"min"`
	Max      float64   `json:"max"`
	// Seats are from 0 to 3.
	Driver    int `json:"driver"`
	Passenger int `json:"passenger"`
	Rear      int `json:"rear"`
}

const (
	usualMin, usualMax = 15, 28
	usualTarget        = 20
)

// read asks for the state of the car. The cached one answers while it sleeps, and never wakes it.
func (c client) read(ctx context.Context, k kept, token string, cached bool) (*Car, error) {
	path := "/api/1/vehicles/" + url.PathEscape(k.VIN) + "/vehicle_data"
	if cached {
		path += "_cached"
	} else {
		path += "?endpoints=" + url.QueryEscape("charge_state;climate_state;gui_settings")
	}
	var answer struct {
		Charge *struct {
			Level    int     `json:"battery_level"`
			Limit    int     `json:"charge_limit_soc"`
			Range    float64 `json:"battery_range"`
			State    string  `json:"charging_state"`
			Minutes  int     `json:"minutes_to_full_charge"`
			Measured int64   `json:"timestamp"`
		} `json:"charge_state"`
		Climate struct {
			Inside     *float64 `json:"inside_temp"`
			Outside    *float64 `json:"outside_temp"`
			On         bool     `json:"is_climate_on"`
			Target     float64  `json:"driver_temp_setting"`
			Min        float64  `json:"min_avail_temp"`
			Max        float64  `json:"max_avail_temp"`
			Left       int      `json:"seat_heater_left"`
			Right      int      `json:"seat_heater_right"`
			RearLeft   int      `json:"seat_heater_rear_left"`
			RearCenter int      `json:"seat_heater_rear_center"`
			RearRight  int      `json:"seat_heater_rear_right"`
		} `json:"climate_state"`
		GUI struct {
			Distance string `json:"gui_distance_units"`
		} `json:"gui_settings"`
	}
	if _, err := c.api(ctx, http.MethodGet, k.Base, path, token, nil, &answer); err != nil {
		return nil, err
	}
	if answer.Charge == nil {
		return nil, failed(refused, "no battery in the answer")
	}
	charge, climate := answer.Charge, answer.Climate
	car := &Car{
		At: time.Now(), Battery: min(100, max(0, charge.Level)), Limit: charge.Limit, Range: charge.Range, Miles: strings.HasPrefix(answer.GUI.Distance, "mi"),
		Charging: charge.State, Minutes: charge.Minutes, Inside: climate.Inside, Outside: climate.Outside, Climate: climate.On,
		Target: climate.Target, Min: climate.Min, Max: climate.Max,
		Driver: level(climate.Left), Passenger: level(climate.Right), Rear: level(max(climate.RearLeft, climate.RearCenter, climate.RearRight)),
	}
	if charge.Measured > 0 {
		car.At = time.UnixMilli(charge.Measured)
	}
	if car.Min <= 0 || car.Max <= car.Min {
		car.Min, car.Max = usualMin, usualMax
	}
	if car.Target <= 0 {
		car.Target = usualTarget
	}
	return car, nil
}

func level(n int) int { return min(3, max(0, n)) }

// wake asks once, as each time is paid for, then waits for the car.
func (c client) wake(ctx context.Context, k kept, token string, every time.Duration) error {
	path := "/api/1/vehicles/" + url.PathEscape(k.VIN)
	var car struct {
		State string `json:"state"`
	}
	if _, err := c.api(ctx, http.MethodPost, k.Base, path+"/wake_up", token, nil, &car); err != nil && reasonOf(err) != isAsleep {
		return err
	}
	for car.State != "online" {
		select {
		case <-ctx.Done():
			return failed(isAsleep, "the car did not wake up")
		case <-time.After(every):
		}
		if _, err := c.api(ctx, http.MethodGet, k.Base, path, token, nil, &car); err != nil && reasonOf(err) != isAsleep {
			return err
		}
	}
	return nil
}
