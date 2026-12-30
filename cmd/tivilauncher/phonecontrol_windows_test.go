package main

import (
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"tivilauncher/internal/config"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/voice"
)

// Nothing here may change the sound, the networks or the power of this PC, open a
// site or reach a service.
type phoneTest struct {
	*Launcher
	t    *testing.T
	told []voice.Intent
}

func newPhoneTest(t *testing.T) *phoneTest {
	cfg := config.DefaultLauncher()
	cfg.Assistant.Engine = config.EngineClaude // without a key, it asks nobody
	p := &phoneTest{Launcher: newLauncher(cfg, false, testPaths(t), slog.New(slog.DiscardHandler)), t: t}
	p.emit, p.showHome = func(Snapshot) {}, func() {}
	p.chooseNews() // reads nothing before it runs
	p.tell = func(event string, data any) {
		if event == "order" {
			p.told = append(p.told, data.(voice.Intent))
		}
	}
	return p
}

// do returns the answer as the phone reads it.
func (p *phoneTest) do(name, argument string) string {
	p.t.Helper()
	answer, err := p.phoneDo(p.t.Context(), name, json.RawMessage(argument))
	if err != nil {
		p.t.Errorf("%s %s: %v", name, argument, err)
	}
	said, err := json.Marshal(answer)
	if err != nil {
		p.t.Fatal(err)
	}
	return string(said)
}

func (p *phoneTest) refused(name string, arguments ...string) {
	p.t.Helper()
	for _, argument := range arguments {
		if _, err := p.phoneDo(p.t.Context(), name, json.RawMessage(argument)); err == nil {
			p.t.Errorf("accepted %s %s", name, argument)
		}
	}
}

func TestLooksOfPhones(t *testing.T) {
	p := newPhoneTest(t)
	for id, part := range map[string]string{
		"commands": `"volume":`, "radio": `"stations":[{`, "news": `"feeds":[{`, "web": `"search":`,
		"assistant": `"turns":[]`, "wifi": `"ethernet":[]`, "bluetooth": `"searching":false`, "settings": `"pages":[]`,
	} {
		if got := p.do("look", `{"id":"`+id+`"}`); !strings.Contains(got, part) {
			t.Errorf("%s: %s", id, got)
		}
	}
	if got := p.do("look", `{"id":"settings"}`); !strings.Contains(got, `"update":{"status":`) || !strings.Contains(got, `"apps":[{`) {
		t.Errorf("settings: %s", got)
	}
	p.refused("look", `{"id":"server"}`, `{}`)
}

func TestConnectionsForPhones(t *testing.T) {
	p := newPhoneTest(t)
	expect := func(want ...string) {
		t.Helper()
		for _, screen := range want {
			if got := p.connectionScreen(); got != screen {
				t.Errorf("looks after %q, want %q", got, screen)
			}
		}
	}
	expect("")
	p.do("look", `{"id":"wifi"}`)
	expect("ethernet", "wifi", "wifi") // the wired cards once, then the networks
	time.Sleep(10 * time.Millisecond)  // the clock of Windows is coarse
	p.do("look", `{"id":"bluetooth"}`)
	expect("bluetooth")
	p.screen = screenEthernet
	expect("ethernet") // the TV wins
	p.screen = screenSettings
	expect("bluetooth")
	p.looked[screenWiFi], p.looked[screenBluetooth] = time.Now().Add(-lookTime), time.Now().Add(-lookTime)
	expect("settings")

	// These do not reach the hardware while nothing was searched for.
	for _, argument := range []string{`{"method":"search"}`, `{"method":"refuse"}`, `{"method":"answer","text":"0000"}`} {
		if got := p.do("connection", argument); got != `""` {
			t.Errorf("%s: %s", argument, got)
		}
	}
	if got := p.do("connection", `{"method":"pair","id":"x"}`); got != `"unreachable"` {
		t.Errorf("pair: %s", got)
	}
	p.refused("connection", `{"method":"reset"}`, `{}`)
}

func TestCommandsForPhones(t *testing.T) {
	p := newPhoneTest(t)
	p.refused("volume", `{}`, `{"value":101}`, `{"value":-1}`, `{"value":2.5}`, `{"value":"5"}`)
	p.refused("control", `{"method":"stop"}`)
	if got := p.do("control", `{"method":"toggle"}`); got != `{"done":false}` {
		t.Errorf("nothing plays: %s", got)
	}
	p.do("radio", `{"method":"play","id":"fip"}`)
	if view := p.phoneShow("").(PhoneView); view.Radio != "FIP" {
		t.Errorf("radio = %q", view.Radio)
	}
	if got := p.do("control", `{"method":"toggle"}`); got != `{"done":true}` || p.radio.Playing() {
		t.Errorf("the radio goes on: %s", got)
	}
	p.do("radio", `{"method":"keep","id":"fip"}`)
	if !p.radio.State().Stations[0].Favourite {
		t.Error("not kept")
	}
	p.do("radio", `{"method":"unkeep","id":"fip"}`)
	p.do("radio", `{"method":"stop"}`)
	p.refused("radio", `{"method":"play","id":"x"}`, `{"method":"x"}`)

	// The video is told itself, and its own orders still take a fraction.
	var told []string
	p.videos.tell = func(args ...string) error { told = append(told, strings.Join(args, " ")); return nil }
	p.arrange(func(s *stage.Stage) { s.Full(videoID) })
	for _, method := range []string{"toggle", "pause", "play", "next"} {
		if got := p.do("control", `{"method":"`+method+`"}`); got != `{"done":true}` {
			t.Errorf("%s: %s", method, got)
		}
	}
	p.do("video", `{"do":"seek","value":12.5}`)
	if len(told) != 5 {
		t.Errorf("told %q", told)
	}
}

func TestPowerForPhones(t *testing.T) {
	p := newPhoneTest(t)
	done := make(chan string, len(phonePowers))
	p.phonePower = func(action string) error { done <- action; return nil }
	p.refused("power", `{"method":"desktop"}`, `{"method":"uninstall"}`, `{}`)
	for _, method := range phonePowers {
		p.do("power", `{"method":"`+method+`"}`)
	}
	var got []string
	for range phonePowers {
		select {
		case action := <-done:
			got = append(got, action)
		case <-time.After(10 * powerDelay):
			t.Fatalf("only %q", got)
		}
	}
	slices.Sort(got)
	if want := slices.Sorted(slices.Values(phonePowers)); !slices.Equal(got, want) {
		t.Errorf("did %q", got)
	}
	// Black only: it touches nothing.
	if err := p.powerFromPhone("black"); err != nil || !p.Snapshot().Menu.Black {
		t.Errorf("black: %v %+v", err, p.Snapshot().Menu)
	}
}

func TestTimerAndStageForPhones(t *testing.T) {
	p := newPhoneTest(t)
	p.do("timer", `{"value":30}`)
	if view := p.phoneShow("").(PhoneView); view.Sleep != 30 || view.Warning || view.Undo || view.Place != "bottom-right" {
		t.Errorf("view = %+v", view)
	}
	p.do("timer", `{"method":"later"}`)
	p.do("timer", `{"value":0}`)
	p.refused("timer", `{}`, `{"value":-5}`)

	p.arrange(func(s *stage.Stage) { s.Full(playerID) })
	p.do("corner", `{"id":"twitch-player"}`)
	p.do("place", `{"id":"top-left"}`)
	p.refused("place", `{"id":"middle"}`)
	p.do("fill", `{"id":"twitch-player"}`)
	p.do("corner", `{"id":"twitch-player"}`)
	if view := p.phoneShow("").(PhoneView); !view.Undo || view.Place != "top-left" {
		t.Errorf("view = %+v", view)
	}
	p.do("undo", `{}`)
	if view := p.phoneShow("").(PhoneView); view.Undo || view.Open[0].Mode != stage.Main {
		t.Errorf("view = %+v", view)
	}

	p.togglePower()
	p.do("show", `{"id":"news"}`)
	if s := p.Snapshot(); s.Screen != screenNews || s.Menu.Open {
		t.Errorf("shows %q, menu %v", s.Screen, s.Menu)
	}
	p.refused("show", `{"id":"x"}`)
	p.refused("cast", `{}`)
}

func TestNewsAndWebForPhones(t *testing.T) {
	p := newPhoneTest(t)
	id := p.news.State().Feeds[0].ID
	p.do("news", `{"method":"off","id":"`+id+`"}`)
	p.do("news", `{"method":"on","id":"`+id+`"}`)
	p.do("news", `{"method":"refresh"}`)
	if got := p.do("news", `{"method":"add","text":"not an address"}`); got != `"invalid"` {
		t.Errorf("add: %s", got)
	}
	p.refused("news", `{"method":"read","id":"x"}`, `{"method":"remove","id":"`+id+`"}`, `{"method":"on","id":"x"}`, `{}`)

	p.do("web", `{"method":"keep","text":"https://example.com","kind":"Ma page"}`)
	p.do("web", `{"method":"pin","text":"https://example.com"}`)
	if got := p.do("look", `{"id":"web"}`); !strings.Contains(got, `"name":"Ma page","image":"","pinned":true`) {
		t.Errorf("web: %s", got)
	}
	p.do("web", `{"method":"unpin","text":"https://example.com"}`)
	p.do("web", `{"method":"forget","text":"https://example.com"}`)
	p.refused("web", `{"method":"open","text":" "}`, `{"method":"keep","text":"file:///c:/"}`, `{}`)
}

func TestAskingFromPhones(t *testing.T) {
	p := newPhoneTest(t)
	defer p.StopAnswer()
	if got := p.do("ask", `{"text":" mets France Inter "}`); got != `{"asked":false}` || len(p.told) != 1 || p.told[0].Kind != voice.Radio {
		t.Errorf("order: %s %+v", got, p.told)
	}
	p.togglePower()
	p.refused("ask", `{"text":"mets France Inter"}`)
	p.CloseMenu()
	if got := p.do("ask", `{"text":"qui a peint la Joconde","date":"`+strings.Repeat("é", 200)+`"}`); got != `{"asked":true}` {
		t.Errorf("question: %s", got)
	}
	if turns := p.assistant.State().Turns; len(turns) != 1 || turns[0].Question != "qui a peint la Joconde" {
		t.Errorf("turns = %+v", turns)
	}
	p.do("ask", `{"method":"stop"}`)
	p.refused("ask", `{"text":"  "}`, `{"text":"`+strings.Repeat("a", maxQuestion+1)+`"}`)
	if cut("été", 2) != "ét" {
		t.Error("cut in the middle of a character")
	}
}

func TestSettingsForPhones(t *testing.T) {
	p := newPhoneTest(t)
	p.refused("option", `{"id":"theme","text":"nordic"}`) // the TV has not given its pages
	p.ShownSettings([]PhonePage{{ID: "look", Options: []PhoneOption{
		{ID: "theme", Values: []PhoneValue{{ID: "nordic"}, {ID: "oled"}}},
		{ID: "discoverOff", Many: true, Value: "a,old", Values: []PhoneValue{{ID: "a"}, {ID: "b"}}},
		{ID: "server", Screen: "server"},
		{ID: "reset", Values: []PhoneValue{{ID: "true"}}},
	}}, {ID: "empty"}})
	if got := p.do("look", `{"id":"settings"}`); !strings.Contains(got, `"screen":"server"`) || strings.Contains(got, "null") {
		t.Errorf("settings: %s", got)
	}
	for _, argument := range []string{`{"id":"theme","text":"oled"}`, `{"id":"discoverOff","text":"a,b"}`, `{"id":"discoverOff","text":"old,b"}`, `{"id":"discoverOff","text":""}`} {
		p.do("option", argument)
	}
	if ui := p.Snapshot().UI; ui.Theme != "oled" || ui.DiscoverOff != "" {
		t.Errorf("ui = %+v", ui)
	}
	p.refused("option", `{"id":"theme","text":"velvet"}`, `{"id":"theme","text":""}`, `{"id":"theme","text":"oled,nordic"}`,
		`{"id":"discoverOff","text":"a,c"}`, `{"id":"server","text":""}`, `{"id":"language","text":"en"}`, `{"id":"reset","text":"true"}`)

	p.do("app", `{"method":"hide","id":"twitch"}`)
	if got := p.phoneShow("").(PhoneView).Apps; slices.ContainsFunc(got, func(a AppView) bool { return a.ID == "twitch" }) {
		t.Error("still shown")
	}
	p.do("app", `{"method":"show","id":"twitch"}`)
	var ids []string
	for _, a := range p.phoneShow("").(PhoneView).Apps {
		ids = append(ids, a.ID)
	}
	slices.Reverse(ids)
	sorted, _ := json.Marshal(ids)
	p.do("app", `{"method":"sort","ids":`+string(sorted)+`}`)
	if first := p.phoneShow("").(PhoneView).Apps[0].ID; first != ids[0] {
		t.Errorf("first = %q, want %q", first, ids[0])
	}
	p.refused("app", `{"method":"sort","ids":[]}`, `{"method":"remove","id":"twitch"}`)
}

// Signed out everywhere: nothing is asked of the services.
func TestServicesForPhones(t *testing.T) {
	p := newPhoneTest(t)
	if got := p.do("search", `{"kind":"youtube","text":"x"}`); got != `{"youtube":[]}` {
		t.Errorf("search: %s", got)
	}
	if got := p.do("twitch", `{"method":"say","id":"1","text":"salut"}`); got != `"sign-in"` {
		t.Errorf("say: %s", got)
	}
	p.refused("twitch", `{"method":"say","id":"1","text":"`+strings.Repeat("a", maxChat+1)+`"}`, `{"method":"say","text":"x"}`)
	p.refused("youtube", `{"id":"x"}`)
}

// What would give away a key, an account or the PC stays on the TV.
func TestKeptFromPhones(t *testing.T) {
	p := newPhoneTest(t)
	for _, name := range []string{"server", "key", "signout", "signin", "reset", "uninstall", "forget-phones", "desktop", "boots", "restart"} {
		p.refused(name, `{}`, `{"id":"twitch","method":"forget"}`)
	}
	p.refused("module", `{"id":"seerr","method":"connect","argument":{}}`, `{"id":"seerr","method":"forget","argument":{}}`,
		`{"id":"files","method":"phones","argument":{"on":true}}`)
}
