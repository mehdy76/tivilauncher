package voice

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// noise and voiced make up a room and somebody speaking in it, in syllables.
func noise(d time.Duration, level float64) []int16 {
	r := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same sound each time is the purpose
	out := make([]int16, int(d.Seconds()*Rate))
	for i := range out {
		out[i] = int16(r.NormFloat64() * level * math.MaxInt16)
	}
	return out
}

func voiced(d time.Duration, level float64) []int16 {
	out := noise(d, 0.001)
	for i := range out {
		t := float64(i) / Rate
		out[i] += int16(level * math.MaxInt16 * math.Abs(math.Sin(2*math.Pi*2*t)) * math.Sin(2*math.Pi*200*t))
	}
	return out
}

func join16(parts ...[]int16) (all []int16) {
	for _, p := range parts {
		all = append(all, p...)
	}
	return all
}

// feed gives the sound by blocks of 50 ms and returns when the detector stops.
func feed(d *detector, sound []int16) time.Duration {
	const block = Rate / 20
	for i := 0; i+block <= len(sound); i += block {
		d.add(sound[i : i+block])
		if d.ended() {
			return duration(i + block)
		}
	}
	return -1
}

func TestDetector(t *testing.T) {
	const s = time.Second
	for _, c := range []struct {
		name  string
		sound []int16
		heard bool
		ends  time.Duration
	}{
		{"speech after a silence", join16(noise(s, 0.001), voiced(2*s, 0.2), noise(5*s, 0.001)), true, 4200 * time.Millisecond},
		{"speech at once", join16(voiced(2*s, 0.2), noise(5*s, 0.001)), true, 3200 * time.Millisecond},
		{"in a noisy room", join16(noise(s, 0.02), voiced(2*s, 0.4), noise(5*s, 0.02)), true, 4200 * time.Millisecond},
		{"a quiet microphone", join16(noise(s, 0.0003), voiced(2*s, 0.01), noise(5*s, 0.0003)), true, 4200 * time.Millisecond},
		{"zeros first", join16(make([]int16, Rate/2), noise(8*s, 0.02)), false, 6 * s},
		{"only noise", noise(8*s, 0.02), false, 6 * s},
		{"only zeros", make([]int16, 8*Rate), false, 6 * s},
		{"a click", join16(noise(s, 0.001), voiced(100*time.Millisecond, 0.5), noise(8*s, 0.001)), false, 6 * s},
		{"endless speech", voiced(20*s, 0.2), true, 15 * s},
	} {
		d := &detector{}
		ends := feed(d, c.sound)
		if d.heard() != c.heard || (ends-c.ends).Abs() > 150*time.Millisecond {
			t.Errorf("%s: heard %v, ended at %v; want %v, %v", c.name, d.heard(), ends, c.heard, c.ends)
		}
	}
}

func TestSpeechIsTrimmed(t *testing.T) {
	d := &detector{}
	feed(d, join16(noise(3*time.Second, 0.0003), voiced(2*time.Second, 0.02), noise(5*time.Second, 0.0003)))
	got := d.speech()
	if l := duration(len(got)); l < 2300*time.Millisecond || l > 2800*time.Millisecond {
		t.Errorf("kept %v of 2 s of speech", l)
	}
	var peak int16
	for _, v := range got {
		peak = max(peak, v)
	}
	if peak < 20000 {
		t.Errorf("still quiet: peak %d", peak)
	}
}

// fake is a microphone that gives a sound, then an error or nothing.
type fake struct {
	name  string
	opens bool
	sound []int16
	err   error
	hold  bool // keeps the microphone open after the sound
}

func (f fake) Name() string { return f.name }

func (f fake) Record(ctx context.Context, emit func([]int16)) error {
	if f.opens {
		emit(nil)
	}
	for i := 0; i < len(f.sound); i += Rate / 20 {
		emit(f.sound[i:min(i+Rate/20, len(f.sound))])
	}
	if f.hold {
		<-ctx.Done()
	}
	return f.err
}

func service(states *[]State, sources ...Source) *Service {
	s := New(Options{Changed: func(st State) {
		if states != nil {
			*states = append(*states, st)
		}
	}})
	s.sources = sources
	s.transcribe = func(context.Context, []int16, string) (string, error) { return " Monte le son. ", nil }
	return s
}

func TestListen(t *testing.T) {
	speech := join16(noise(time.Second, 0.001), voiced(time.Second, 0.2), noise(2*time.Second, 0.001))
	absent := fake{name: "remote", err: errors.New("absent")}
	silent := fake{name: "remote", opens: true, err: errors.New("no sound")}
	pc := fake{name: "pc", opens: true, sound: speech, hold: true}
	noPC := fake{name: "pc", err: &Error{Code: NoMicrophone}}
	for _, c := range []struct {
		name    string
		sources []Source
		code    Code
		source  string
	}{
		{"the remote", []Source{fake{name: "remote", opens: true, sound: speech}, noPC}, "", "remote"},
		{"no remote", []Source{absent, pc}, "", "pc"},
		{"a remote without sound", []Source{silent, pc}, "", "pc"},
		{"half a sentence", []Source{fake{name: "remote", opens: true, sound: speech, err: errors.New("gone")}, noPC}, "", "remote"},
		{"nothing at all", []Source{absent, noPC}, NoMicrophone, ""},
		{"only a silent remote", []Source{silent, noPC}, NothingHeard, ""},
		{"blocked", []Source{absent, fake{name: "pc", err: &Error{Code: MicrophoneBlocked}}}, MicrophoneBlocked, ""},
		{"unexpected", []Source{fake{name: "pc", err: errors.New("x")}}, Failed, ""},
		{"silence", []Source{fake{name: "pc", opens: true, sound: noise(7*time.Second, 0.001), hold: true}}, NothingHeard, ""},
	} {
		var states []State
		text, err := service(&states, c.sources...).listen(t.Context(), "fr")
		if CodeOf(err) != c.code || (c.code == "") != (text == "Monte le son.") {
			t.Errorf("%s: %q, %v", c.name, text, err)
		}
		if states[len(states)-1] != (State{}) {
			t.Errorf("%s: ends with %+v", c.name, states[len(states)-1])
		}
		if c.source != "" && states[len(states)-2] != (State{Status: Transcribing, Source: c.source}) {
			t.Errorf("%s: transcribed as %+v", c.name, states[len(states)-2])
		}
	}
}

func TestStopAndBusy(t *testing.T) {
	var once sync.Once
	heard := make(chan struct{})
	s := New(Options{Changed: func(st State) {
		if st.Status == Listening {
			once.Do(func() { close(heard) })
		}
	}})
	s.Stop() // nothing to stop
	s.sources = []Source{fake{name: "pc", opens: true, sound: voiced(time.Second, 0.2), hold: true}}
	s.transcribe = func(context.Context, []int16, string) (string, error) { return "oui", nil }
	result := make(chan error, 1)
	go func() { _, err := s.listen(context.Background(), "fr"); result <- err }()
	<-heard
	if _, err := s.listen(t.Context(), "fr"); CodeOf(err) != Busy {
		t.Errorf("second Listen: %v", err)
	}
	time.Sleep(100 * time.Millisecond) // for the rest of the sound
	s.Stop()
	s.Stop()
	if err := <-result; err != nil {
		t.Error(err)
	}
}

func TestListenCancelled(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	_, err := service(nil, fake{name: "pc", opens: true, hold: true}).listen(ctx, "fr")
	if CodeOf(err) != Failed || !errors.Is(err, context.DeadlineExceeded) {
		t.Error(err)
	}
}

func TestStalledMicrophone(t *testing.T) {
	_, err := service(nil, fake{name: "pc", opens: true, hold: true}).listen(t.Context(), "fr")
	if !errors.Is(err, errStalled) {
		t.Error(err)
	}
}

func TestNotInstalled(t *testing.T) {
	s := New(Options{Dir: t.TempDir()})
	if s.Available() {
		t.Error("available in an empty folder")
	}
	if _, err := s.Listen(t.Context(), "fr"); CodeOf(err) != NotInstalled {
		t.Error(err)
	}
}

func TestCodeOf(t *testing.T) {
	if CodeOf(nil) != "" || CodeOf(errors.New("x")) != Failed {
		t.Error("wrong code")
	}
}

type startable struct {
	fake
	started *int
}

func (s startable) Start() { *s.started++ }

func TestPrepareNeedsWhisper(t *testing.T) {
	var states []State
	started := 0
	s := service(&states, startable{started: &started}, fake{})
	s.Prepare()
	if started != 0 {
		t.Error("recorded for a recognition that is not installed")
	}
	s.options.Dir = t.TempDir()
	for _, name := range []string{"whisper-cli.exe", "whisper.dll", "ggml.dll", "ggml-base.dll", "ggml-test.bin"} {
		if err := os.WriteFile(filepath.Join(s.options.Dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if s.Prepare(); started != 1 {
		t.Errorf("started %d times", started)
	}
}
