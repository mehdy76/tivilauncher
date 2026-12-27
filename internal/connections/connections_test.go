package connections

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const password = `p<a>s&"w'ord 1` //nolint:gosec // no real password

// fakeWiFi and fakeRadio stand for the hardware: no test may cut the network.
type fakeWiFi struct {
	mu     sync.Mutex
	state  WiFi
	err    error
	scans  int
	joined string
	join   func(ctx context.Context) error
}

func (f *fakeWiFi) Read(context.Context) (WiFi, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.state, f.err
}
func (f *fakeWiFi) Scan() error { f.scans++; return nil }
func (f *fakeWiFi) Switch(_ context.Context, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.state.Status = StatusOff; on {
		f.state.Status = StatusOn
	}
	return nil
}
func (f *fakeWiFi) Join(ctx context.Context, id, password string) error {
	f.joined = id + " " + password
	return f.join(ctx)
}
func (f *fakeWiFi) Leave() error        { return Problem(Refused) }
func (f *fakeWiFi) Forget(string) error { return errors.New("simulated") }

type fakeRadio struct {
	status  Status
	devices []Device
	found   []Device
	pair    func(ctx context.Context, ask func(Ask, string) (string, bool)) error
}

func (f *fakeRadio) Read(context.Context) (Status, []Device, error) {
	if f.status == StatusMissing {
		return "", nil, errMissing
	}
	return f.status, f.devices, nil
}
func (f *fakeRadio) Switch(_ context.Context, on bool) error { return context.DeadlineExceeded }
func (f *fakeRadio) Search(ctx context.Context, found func([]Device)) error {
	found(f.found)
	<-ctx.Done()
	return nil
}
func (f *fakeRadio) Pair(ctx context.Context, _ string, ask func(Ask, string) (string, bool)) error {
	return f.pair(ctx, ask)
}
func (f *fakeRadio) Forget(context.Context, string) error { return nil }

type bench struct {
	*Service
	wifi  *fakeWiFi
	radio *fakeRadio
	logs  *bytes.Buffer
}

func newBench(t *testing.T) *bench {
	b := &bench{wifi: &fakeWiFi{state: WiFi{Status: StatusOn}}, radio: &fakeRadio{status: StatusOn, found: []Device{{ID: "a", Name: "Remote"}, {ID: "b", Name: "Known"}}, devices: []Device{{ID: "b", Name: "Known"}}}, logs: &bytes.Buffer{}}
	b.Service = newService(slog.New(slog.NewTextHandler(b.logs, nil)), func() string { return ScreenBluetooth }, func() {}, b.wifi, b.radio, func() ([]Card, error) { return []Card{{Name: "Ethernet"}}, nil })
	t.Cleanup(b.leave)
	return b
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("never happened: ", what)
}

func TestLooksAtWhatShows(t *testing.T) {
	b := newBench(t)
	b.look(t.Context(), "")
	if s := b.State(); s.WiFi.Status != "" || s.Bluetooth.Status != "" || s.Ethernet != nil {
		t.Errorf("looked for nothing: %+v", s)
	}
	b.look(t.Context(), ScreenSettings)
	if s := b.State(); s.WiFi.Status != StatusOn || s.Bluetooth.Status != StatusOn || len(s.Ethernet) != 1 || b.wifi.scans != 0 {
		t.Errorf("settings: %+v, %d scans", s, b.wifi.scans)
	}
	b.look(t.Context(), ScreenWiFi)
	b.look(t.Context(), ScreenWiFi)
	if b.wifi.scans != 1 {
		t.Errorf("%d scans in a row", b.wifi.scans)
	}
}

func TestMissingAndFailing(t *testing.T) {
	b := newBench(t)
	b.wifi.err, b.radio.status = errMissing, StatusMissing
	b.look(t.Context(), ScreenSettings)
	if s := b.State(); s.WiFi.Status != StatusMissing || s.Bluetooth.Status != StatusMissing {
		t.Errorf("got %+v", s)
	}
	if b.logs.Len() != 0 {
		t.Error("missing hardware is not an error:", b.logs)
	}
	b.wifi.err = errors.New("simulated")
	b.look(t.Context(), ScreenSettings)
	b.look(t.Context(), ScreenSettings)
	if b.State().WiFi.Status != StatusFailed || strings.Count(b.logs.String(), "simulated") != 1 {
		t.Errorf("got %q, log %s", b.State().WiFi.Status, b.logs)
	}
}

func TestJoinTellsNoPassword(t *testing.T) {
	b := newBench(t)
	joining := ""
	b.wifi.join = func(context.Context) error {
		joining = b.State().WiFi.Joining
		if b.LeaveWiFi() != Busy {
			t.Error("two changes at once")
		}
		return Problem(WrongKey)
	}
	if got := b.JoinWiFi("home", password); got != WrongKey || joining != "home" || b.State().WiFi.Joining != "" {
		t.Errorf("got %q, joining %q then %q", got, joining, b.State().WiFi.Joining)
	}
	if b.wifi.joined != "home "+password {
		t.Error("the password was changed on the way")
	}
	for _, text := range []string{b.logs.String(), fmt.Sprintf("%+v", b.State())} {
		if strings.Contains(text, "ord 1") {
			t.Error("the password is told")
		}
	}
}

func TestAnswers(t *testing.T) {
	b := newBench(t)
	for name, answers := range map[string][2]string{
		"switch":      {b.SwitchWiFi(false), Done},
		"refused":     {b.LeaveWiFi(), Refused},
		"error":       {b.ForgetWiFi("home"), Failed},
		"slow":        {b.SwitchBluetooth(true), OutOfReach},
		"not found":   {b.PairBluetooth("nobody"), OutOfReach},
		"device gone": {b.ForgetBluetooth("b"), Done},
	} {
		if answers[0] != answers[1] {
			t.Errorf("%s: got %q, want %q", name, answers[0], answers[1])
		}
	}
	if b.State().WiFi.Status != StatusOff {
		t.Error("the switch did not move")
	}
}

func searched(t *testing.T) *bench {
	b := newBench(t)
	b.look(t.Context(), ScreenBluetooth)
	b.SearchBluetooth()
	eventually(t, "a device is found", func() bool { return len(b.State().Bluetooth.Found) > 0 })
	return b
}

func TestSearchStopsWithTheScreen(t *testing.T) {
	b := searched(t)
	if s := b.State().Bluetooth; !s.Searching || !slices.Equal(s.Found, []Device{{ID: "a", Name: "Remote"}}) {
		t.Errorf("got %+v", s)
	}
	b.look(t.Context(), ScreenSettings)
	eventually(t, "the search stops", func() bool { return !b.State().Bluetooth.Searching })
	if b.State().Bluetooth.Found != nil {
		t.Error("devices of the last time are kept")
	}
}

func TestPairing(t *testing.T) {
	for name, test := range map[string]struct {
		what   Ask
		answer func(*Service)
		want   string
	}{
		"same code":  {AskMatch, func(s *Service) { s.AnswerPairing("", true) }, Done},
		"other code": {AskMatch, func(s *Service) { s.AnswerPairing("", false) }, Cancelled},
		"typed":      {AskEnter, func(s *Service) { s.AnswerPairing("0000", true) }, Done},
		"left":       {AskMatch, func(s *Service) { s.leave() }, Cancelled},
		"given up":   {AskShow, func(s *Service) { s.AnswerPairing("", false) }, Cancelled},
	} {
		t.Run(name, func(t *testing.T) {
			b := searched(t)
			typed := ""
			b.radio.pair = func(ctx context.Context, ask func(Ask, string) (string, bool)) error {
				text, ok := ask(test.what, "123456")
				if typed = text; !ok {
					return Problem(Refused)
				}
				if test.what == AskShow {
					<-ctx.Done() // the user types on the device
				}
				return ctx.Err()
			}
			done := make(chan string)
			go func() { done <- b.PairBluetooth("a") }()
			eventually(t, "the user is asked", func() bool { return b.State().Bluetooth.Pairing == Pairing{"a", "Remote", test.what, "123456"} })
			test.answer(b.Service)
			if got := <-done; got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
			if test.what == AskEnter && typed != "0000" {
				t.Errorf("typed %q", typed)
			}
			if b.State().Bluetooth.Pairing != (Pairing{}) {
				t.Error("still pairing")
			}
			b.AnswerPairing("", false) // late: nothing to stop
		})
	}
}

func TestRun(t *testing.T) {
	b := newBench(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { b.Run(ctx); close(done) }()
	eventually(t, "a first look", func() bool { return b.State().Bluetooth.Status == StatusOn })
	b.Wake()
	cancel()
	<-done
}

// known are the networks of a Windows that connects to those of works.
type known struct {
	list  map[string]string
	works map[string]bool
	asked []string
}

func (k *known) get(name string) (string, uint32, error) { return k.list[name], 0, nil }
func (k *known) set(description string, _ uint32) error {
	k.list["Home"] = description
	return nil
}
func (k *known) remove(name string) error { delete(k.list, name); return nil }
func (k *known) connect(_ context.Context, name string) error {
	k.asked = append(k.asked, name)
	if k.works[name] {
		return nil
	}
	return Problem(WrongKey)
}

func TestJoin(t *testing.T) {
	k := &known{list: map[string]string{}, works: map[string]bool{"Home": true, "Work": true}}
	if err := joinNew(t.Context(), k, "Home", "new", "Work"); err != nil || k.list["Home"] != "new" {
		t.Errorf("got %v, kept %q", err, k.list)
	}
	k.works["Home"] = false
	k.asked = nil
	if err := joinNew(t.Context(), k, "Home", "wrong", "Work"); !errors.Is(err, Problem(WrongKey)) {
		t.Errorf("got %v", err)
	}
	if k.list["Home"] != "new" {
		t.Error("a wrong password replaced the one that Windows had")
	}
	if !slices.Equal(k.asked, []string{"Home", "Work"}) {
		t.Errorf("did not come back: %v", k.asked)
	}
	k.list = map[string]string{}
	if err := joinNew(t.Context(), k, "Home", "wrong", ""); err == nil || len(k.list) != 0 {
		t.Errorf("a wrong password is kept: %v, %v", k.list, err)
	}
	k.asked = nil
	if err := joinKnown(t.Context(), k, "Home", "Home"); !errors.Is(err, Problem(WrongKey)) || len(k.asked) != 1 {
		t.Errorf("got %v, asked %v", err, k.asked)
	}
}

func TestProfile(t *testing.T) {
	type parsed struct {
		Name           string `xml:"name"`
		SSID           string `xml:"SSIDConfig>SSID>hex"`
		Authentication string `xml:"MSM>security>authEncryption>authentication"`
		Encryption     string `xml:"MSM>security>authEncryption>encryption"`
		Transition     string `xml:"MSM>security>authEncryption>transitionMode"`
		KeyType        string `xml:"MSM>security>sharedKey>keyType"`
		Key            string `xml:"MSM>security>sharedKey>keyMaterial"`
	}
	hexKey := strings.Repeat("0a", 32)
	for name, test := range map[string]struct {
		auth, cipher uint32
		key          string
		want         parsed
	}{
		"open":     {authOpen, cipherNone, "", parsed{Authentication: "open", Encryption: "none"}},
		"owe":      {authOWE, 4, "", parsed{Authentication: "OWE", Encryption: "AES"}},
		"wpa tkip": {authWPAPSK, cipherTKIP, password, parsed{Authentication: "WPAPSK", Encryption: "TKIP", KeyType: "passPhrase", Key: password}},
		"wpa2":     {authRSNPSK, 4, password, parsed{Authentication: "WPA2PSK", Encryption: "AES", KeyType: "passPhrase", Key: password}},
		"wpa2 hex": {authRSNPSK, 4, hexKey, parsed{Authentication: "WPA2PSK", Encryption: "AES", KeyType: "networkKey", Key: hexKey}},
		"wpa3":     {authSAE, 4, password, parsed{Authentication: "WPA3SAE", Encryption: "AES", Transition: "true", KeyType: "passPhrase", Key: password}},
	} {
		t.Run(name, func(t *testing.T) {
			text, err := profile("Tom & Zoé", []byte("Tom & Zoé"), test.auth, test.cipher, test.key)
			if err != nil {
				t.Fatal(err)
			}
			var got parsed
			if err := xml.Unmarshal([]byte(text), &got); err != nil {
				t.Fatal(err)
			}
			test.want.Name, test.want.SSID = "Tom & Zoé", "546F6D2026205A6FC3A9"
			if got != test.want {
				t.Errorf("got %+v", got)
			}
		})
	}
	for name, test := range map[string]struct {
		auth uint32
		key  string
		want string
	}{
		"company":  {6, password, Unsupported},
		"short":    {authRSNPSK, "1234567", WrongKey},
		"long":     {authRSNPSK, strings.Repeat("x", 64), WrongKey},
		"accented": {authRSNPSK, "mot de passé", WrongKey},
	} {
		if _, err := profile("Home", []byte("Home"), test.auth, 4, test.key); !errors.Is(err, Problem(test.want)) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if securityOf(authOpen, 1) != SecurityOther {
		t.Error("WEP is not for the launcher")
	}
}

func TestNetworkName(t *testing.T) {
	for want, ssid := range map[string][]byte{"Zoé": []byte("Zoé"), "Café": {'C', 'a', 'f', 0xe9}, "": {0, 0, 0}} {
		if got := networkName(ssid); got != want {
			t.Errorf("%v: got %q, want %q", ssid, got, want)
		}
	}
}
