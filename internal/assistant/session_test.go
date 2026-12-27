package assistant

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fake struct {
	mu     sync.Mutex
	status []Code // one a call, the last one stays
	asked  []Question
	ask    func(context.Context, Question, func(string)) (Answer, error)
}

func (f *fake) Status(context.Context) Code {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.status) == 0 {
		return Ready
	}
	code := f.status[0]
	if len(f.status) > 1 {
		f.status = f.status[1:]
	}
	return code
}

func (f *fake) Ask(ctx context.Context, q Question, onText func(string)) (Answer, error) {
	f.mu.Lock()
	f.asked = append(f.asked, q)
	ask := f.ask
	f.mu.Unlock()
	if ask != nil {
		return ask(ctx, q, onText)
	}
	onText("answer to " + q.Text)
	return Answer{Text: "answer to " + q.Text}, nil
}

func newTestSession(f *fake, changed func()) *Session {
	s := NewSession(func() Settings { return Settings{} }, func(string) string { return "" }, nil, changed)
	s.engine = func(Settings, string) (Engine, error) { return f, nil }
	s.start = func(string) error { return errors.New("not in tests") }
	s.wait, s.probe = time.Second, time.Millisecond
	return s
}

func idle(t *testing.T, s *Session) State {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if state := s.State(); !state.Busy {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatal("still busy")
		}
	}
}

func put(t *testing.T, s *Session, text string) {
	t.Helper()
	if err := s.Ask(context.Background(), text, "fr", Facts{}); err != nil {
		t.Fatal(err)
	}
}

func TestSessionKeepsAShortConversation(t *testing.T) {
	f := &fake{}
	s := newTestSession(f, nil)
	if state := s.State(); state.Turns == nil || state.Engine != "ollama" || state.Model != DefaultOllamaModel {
		t.Fatalf("new session: %+v", state)
	}
	if err := s.Ask(context.Background(), "  ", "fr", Facts{}); !errors.Is(err, ErrEmpty) {
		t.Errorf("empty question: %v", err)
	}
	for i := range maxTurns + 2 {
		put(t, s, strings.Repeat("q", i+1))
		idle(t, s)
	}
	state := s.State()
	if len(state.Turns) != maxTurns || state.Turns[0].Question != "qqq" || state.Code != "" {
		t.Errorf("got %d turns from %q, code %q", len(state.Turns), state.Turns[0].Question, state.Code)
	}
	s.Clear()
	if state := s.State(); len(state.Turns) != 0 || state.Turns == nil {
		t.Errorf("cleared: %+v", state)
	}
}

func TestSessionDoesNotSendFailures(t *testing.T) {
	f := &fake{}
	s := newTestSession(f, nil)
	put(t, s, "one")
	idle(t, s)
	f.ask = func(context.Context, Question, func(string)) (Answer, error) {
		return Answer{Text: "half"}, &Error{Code: Timeout}
	}
	put(t, s, "two")
	state := idle(t, s)
	if state.Code != Timeout || state.Turns[1] != (Exchange{"two", "half…", true}) {
		t.Errorf("failure: %+v", state)
	}
	f.ask = func(context.Context, Question, func(string)) (Answer, error) {
		return Answer{}, &Error{Code: KeyMissing}
	}
	put(t, s, "three")
	if state := idle(t, s); state.Code != KeyMissing || state.Turns[2] != (Exchange{Question: "three"}) {
		t.Errorf("no answer: %+v", state)
	}
	f.ask = nil
	put(t, s, "four")
	state = idle(t, s)
	if len(state.Turns) != 3 || state.Code != "" {
		t.Errorf("the question without answer stayed: %+v", state)
	}
	if got := f.asked[3].History; !slices.Equal(got, []Turn{{"one", "answer to one"}}) {
		t.Errorf("history %+v", got)
	}
}

func TestSessionStops(t *testing.T) {
	for _, partial := range []string{"", "so far"} {
		f := &fake{}
		s := newTestSession(f, nil)
		started, ended := make(chan struct{}), make(chan struct{})
		f.ask = func(ctx context.Context, _ Question, onText func(string)) (Answer, error) {
			onText(partial)
			close(started)
			<-ctx.Done()
			onText("too late")
			defer close(ended)
			return Answer{Text: "too late"}, ctx.Err()
		}
		put(t, s, "one")
		<-started
		if err := s.Ask(context.Background(), "two", "fr", Facts{}); !errors.Is(err, ErrBusy) {
			t.Errorf("second question: %v", err)
		}
		s.Stop()
		<-ended
		state := s.State()
		var want []Exchange
		if partial != "" {
			want = []Exchange{{"one", "so far…", true}}
		}
		if state.Busy || state.Code != "" || !slices.Equal(state.Turns, want) {
			t.Errorf("stopped after %q: %+v", partial, state)
		}
	}
}

func TestSessionTellsNotTooOften(t *testing.T) {
	var told atomic.Int32
	f := &fake{}
	s := newTestSession(f, func() { told.Add(1) })
	s.between = time.Hour
	f.ask = func(_ context.Context, _ Question, onText func(string)) (Answer, error) {
		for i := range 100 {
			onText(strings.Repeat("a", i+1))
		}
		return Answer{Text: "a"}, nil
	}
	put(t, s, "one")
	idle(t, s)
	time.Sleep(20 * time.Millisecond)
	if n := told.Load(); n != 2 { // the question, and the end
		t.Errorf("told %d times", n)
	}

	// A text that stalls is still shown.
	s.between = 10 * time.Millisecond
	release := make(chan struct{})
	f.ask = func(_ context.Context, _ Question, onText func(string)) (Answer, error) {
		onText("early")
		<-release
		return Answer{Text: "early"}, nil
	}
	told.Store(0)
	put(t, s, "two")
	for deadline := time.Now().Add(5 * time.Second); told.Load() < 2; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the text was never told")
		}
	}
	close(release)
	idle(t, s)
}

func TestSessionStartsOllama(t *testing.T) {
	for address, host := range map[string]string{"": "", "localhost:1234": "localhost:1234"} {
		f := &fake{status: []Code{NotRunning, NotRunning, NotRunning, Ready}}
		s := newTestSession(f, nil)
		s.settings = func() Settings { return Settings{Address: address} }
		var started []string
		s.start = func(h string) error { started = append(started, h); return nil }
		put(t, s, "one")
		idle(t, s)
		if !slices.Equal(started, []string{host}) || len(f.asked) != 1 {
			t.Errorf("%q: started %q, asked %d", address, started, len(f.asked))
		}
	}
	// Another machine is "offline", never "not running": nothing is started.
	for _, code := range []Code{Ready, Offline, ModelMissing, NotInstalled} {
		f := &fake{status: []Code{code}}
		s := newTestSession(f, nil)
		s.start = func(string) error { t.Errorf("started for %s", code); return nil }
		put(t, s, "one")
		idle(t, s)
	}
	o, err := NewOllama("192.0.2.1:11434", "")
	if err != nil {
		t.Fatal(err)
	}
	o.installed = func() bool { return true }
	if got := o.unreachable(); got != Offline {
		t.Errorf("another machine is %s", got)
	}
}

func TestSessionReadsTheKeyEachTime(t *testing.T) {
	var keys []string
	key := "first"
	s := NewSession(func() Settings { return Settings{Engine: "claude"} }, func(string) string { return key }, nil, nil)
	s.engine = func(_ Settings, k string) (Engine, error) { keys = append(keys, k); return &fake{}, nil }
	s.start = func(string) error { t.Error("Ollama started for Claude"); return nil }
	put(t, s, "one")
	idle(t, s)
	key = "second"
	put(t, s, "two")
	if state := idle(t, s); state.Engine != "claude" || !slices.Equal(keys, []string{"first", "second"}) {
		t.Errorf("keys %q, %+v", keys, state)
	}
}

// fakeVoice notes what it is asked.
type fakeVoice struct {
	mu    sync.Mutex
	calls []string
}

func (v *fakeVoice) note(call string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.calls = append(v.calls, call)
}
func (v *fakeVoice) Follow(text string) { v.note("follow " + text) }
func (v *fakeVoice) End(text string)    { v.note("end " + text) }
func (v *fakeVoice) Stop()              { v.note("stop") }

func (v *fakeVoice) take() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	calls := v.calls
	v.calls = nil
	return calls
}

func TestVoice(t *testing.T) {
	f, v := &fake{}, &fakeVoice{}
	s := newTestSession(f, nil)
	s.Aloud = func(string) Voice { return v }
	ask := func(text string, want ...string) {
		t.Helper()
		if err := s.Ask(t.Context(), text, "fr", Facts{}); err != nil {
			t.Fatal(err)
		}
		idle(t, s)
		if got := v.take(); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	ask("a", "follow answer to a", "end answer to a")
	s.Stop() // the answer is complete, but maybe not yet said
	s.Stop()
	if got := v.take(); !slices.Equal(got, []string{"stop"}) {
		t.Errorf("stopped: %q", got)
	}
	ask("b", "follow answer to b", "end answer to b")
	ask("c", "stop", "follow answer to c", "end answer to c") // the previous voice first
	f.ask = func(context.Context, Question, func(string)) (Answer, error) {
		return Answer{Text: "here it is", Launched: "youtube"}, nil
	}
	ask("play", "stop", "stop")
	f.ask = func(context.Context, Question, func(string)) (Answer, error) { return Answer{}, errors.New("broken") }
	ask("fail", "stop")
	s.Aloud = func(string) Voice { return nil }
	f.ask = nil
	ask("silent")
}
