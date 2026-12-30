package cast

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestAirPlayLines(t *testing.T) {
	for line, want := range map[string]State{
		"Initialized server socket(s)":                                      {Status: Waiting},
		`*** CLIENT MUST NOW ENTER PIN = "0427" AS AIRPLAY PASSWORD`:        {Status: Asking, Code: "0427"},
		"registered new client: Salon DeviceID = AA PK = ":                  {Status: Waiting},
		"Begin streaming to GStreamer video pipeline":                       {Status: Showing},
		`connection request from Begin streaming to GStreamer (iPhone17,1)`: {},
		"": {},
	} {
		if got, ok := parseAirPlay(line); got != want || ok != (want != State{}) {
			t.Errorf("%q: %+v, %v", line, got, ok)
		}
	}
}

func TestLine(t *testing.T) {
	for _, s := range []State{{Status: Waiting}, {Status: Asking, Code: "12345678"}, {Status: Showing}, {Status: Failed, Reason: ReasonWiFi}, {Status: Failed}} {
		if got, ok := ParseLine(Line(s)); !ok || got != s {
			t.Errorf("%q: %+v, %v", Line(s), got, ok)
		}
	}
	for _, line := range []string{"", "cast", "cast asking", "cast waiting more", "cast other", "cast asking 1 2", "cast failed Not-A-Word", "hello waiting"} {
		if got, ok := ParseLine(line); ok {
			t.Errorf("%q: %+v", line, got)
		}
	}
}

func TestAirPlayEnvironment(t *testing.T) {
	p := AirPlay(`C:\uxplay.exe`, "TV", "devices", `C:\cache.bin`, []string{"10.0.0.2", "192.168.1.2"}, []string{"PATH=x", "Gst_Plugin_Path=y", "HOME=z", "TEMP=w"})
	if want := []string{"PATH=x", "TEMP=w", `GST_REGISTRY=C:\cache.bin`, "UXPLAY_MDNS_IPV4=10.0.0.2,192.168.1.2"}; !slices.Equal(p.Env, want) {
		t.Errorf("%q", p.Env)
	}
}

// fake is a receiver that the test makes speak.
type fake struct {
	mu     sync.Mutex
	starts int
	args   []string // of the last start
	say    *io.PipeWriter
	told   []State
}

func (f *fake) start(ctx context.Context, p Program, output func(io.Reader)) error {
	reader, writer := io.Pipe()
	f.mu.Lock()
	f.starts++
	f.args = p.Args
	f.say = writer
	f.mu.Unlock()
	defer context.AfterFunc(ctx, func() { _ = writer.Close() })()
	output(reader)
	return errors.New("ended")
}

func (f *fake) line(s State) {
	f.mu.Lock()
	say := f.say
	f.mu.Unlock()
	_, _ = io.WriteString(say, "noise\n"+Line(s)+"\n")
	synctest.Wait()
}

func (f *fake) end() {
	f.mu.Lock()
	_ = f.say.Close()
	f.mu.Unlock()
	synctest.Wait()
}

func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts
}

func (f *fake) take() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []string
	for _, s := range f.told {
		all = append(all, Line(s))
	}
	f.told = nil
	return strings.Join(all, ", ")
}

func TestReceiver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fake{}
		r := New(slog.New(slog.DiscardHandler), func(s State) {
			f.mu.Lock()
			f.told = append(f.told, s)
			f.mu.Unlock()
		})
		r.start = f.start
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() { r.Run(ctx); close(done) }()
		synctest.Wait()
		check := func(what, want string) {
			t.Helper()
			if got := f.take(); got != want {
				t.Errorf("%s: %q, want %q", what, got, want)
			}
		}
		check("off", "")
		p := Miracast("", "TV", true, false)
		r.Set(&p)
		synctest.Wait()
		if len(f.args) != 2 {
			t.Errorf("first start: %q", f.args)
		}
		f.line(State{Status: Waiting})
		check("on", "cast starting, cast waiting")

		f.line(State{Status: Asking, Code: "1234"})
		time.Sleep(codeTime / 2)
		f.line(State{Status: Asking, Code: "5678"})
		time.Sleep(codeTime*3/4 + time.Second)
		synctest.Wait()
		check("two codes", "cast asking 1234, cast asking 5678")
		time.Sleep(codeTime)
		synctest.Wait()
		check("nobody typed it", "cast waiting")

		f.line(State{Status: Showing})
		r.Closed()
		check("a picture, then none", "cast showing, cast waiting")
		f.line(State{Status: Showing})
		f.end()
		time.Sleep(firstTry + time.Millisecond)
		synctest.Wait()
		if check("closed by the user", "cast showing, cast starting"); f.count() != 2 || len(f.args) != 1 {
			t.Errorf("started %d times", f.count())
		}

		f.line(State{Status: Failed, Reason: ReasonWiFi})
		for range 8 { // less and less often
			f.end()
			time.Sleep(lastTry + time.Millisecond)
			synctest.Wait()
		}
		if check("no Wi-Fi", "cast failed wifi"); f.count() != 10 {
			t.Errorf("started %d times", f.count())
		}
		f.line(State{Status: Waiting})
		check("the Wi-Fi is back", "cast waiting")

		r.Set(nil)
		synctest.Wait()
		check("off again", "cast")
		time.Sleep(time.Hour)
		if f.count() != 10 {
			t.Error("started although it is off")
		}
		r.Set(&Program{Parse: ParseLine})
		synctest.Wait()
		cancel()
		<-done
	})
}

func TestCodes(t *testing.T) {
	asks := func(p Program, option string) bool { return slices.Contains(p.Args, option) }
	if with := AirPlay("", "TV", "devices", "", nil, nil); !asks(with, "-pin") || !asks(with, "devices") {
		t.Errorf("%q", with.Args)
	}
	if without := AirPlay("", "TV", "", "", nil, nil); asks(without, "-pin") || asks(without, "-reg") || !asks(without, "-vsync") {
		t.Errorf("%q", without.Args)
	}
	if asks(Miracast("", "TV", false, false), "--open") || !asks(Miracast("", "TV", false, true), "--open") {
		t.Error("Miracast")
	}
}

func TestIdentity(t *testing.T) {
	one := identity("TV")
	if one != identity("TV") || one == identity("Other") {
		t.Error("not that of the TV")
	}
	if card, err := net.ParseMAC(one); err != nil || card[0]&3 != 2 { // made up, and of one device
		t.Errorf("%s: %v", one, err)
	}
}
