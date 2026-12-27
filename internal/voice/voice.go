// Package voice turns a sentence said near the TV into text, and the text into
// what the launcher should do. The sound stays in memory and on this PC: the
// recognition is whisper.cpp, a program run next to the launcher.
package voice

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Code says why nothing was understood. The frontend translates it.
type Code string

// The codes are a closed set.
const (
	NotInstalled      Code = "not_installed" // whisper or its model is missing
	NoMicrophone      Code = "no_microphone"
	MicrophoneBlocked Code = "microphone_blocked" // by the privacy settings of Windows
	NothingHeard      Code = "nothing_heard"
	Busy              Code = "busy" // already listening
	Failed            Code = "failed"
)

// Error is why Listen gave no text. Its text is for the log only.
type Error struct {
	Code  Code
	cause error
}

func (e *Error) Error() string {
	if e.cause == nil {
		return "voice: " + string(e.Code)
	}
	return "voice: " + string(e.Code) + ": " + e.cause.Error()
}

// Unwrap gives the cause.
func (e *Error) Unwrap() error { return e.cause }

// CodeOf is the code of an error of Listen, empty when there is none.
func CodeOf(err error) Code {
	var e *Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &e):
		return e.Code
	}
	return Failed
}

// The values of State.Status, besides the empty one.
const (
	Listening    = "listening"
	Transcribing = "transcribing"
)

// State is what to show.
type State struct {
	Status string  `json:"status"` // "", "listening" or "transcribing"
	Source string  `json:"source"` // "remote", "pc" or "phone"
	Level  float64 `json:"level"`  // 0..1, while listening
}

// Rate is the only sample rate used here: whisper wants it.
const Rate = 16000

// Source is a microphone.
type Source interface {
	// Name is "remote", "pc" or "phone".
	Name() string
	// Record calls emit with mono samples at Rate, from one goroutine, until
	// ctx ends or the microphone stops by itself: both give nil. The first
	// call, which may be empty, means that the microphone is open. emit does
	// not keep the slice.
	Record(ctx context.Context, emit func([]int16)) error
}

// Options are the settings of a Service.
type Options struct {
	Dir     string // holds whisper-cli.exe, its DLLs and one ggml-*.bin
	Log     *slog.Logger
	Changed func(State) // called from the goroutine of Listen
	// Remote is tried before the microphone of the PC, which takes over at
	// once if it cannot be opened. It may be nil.
	Remote Source
	// Names are what the user may say now; it may be nil. Model is the choice of
	// the settings, "" or a value of config.Recognition…; it may be nil.
	Names func() Names
	Model func() string
}

const (
	stallTime     = 1500 * time.Millisecond // an open microphone gives sound all the time
	openTime      = 5 * time.Second
	levelInterval = 100 * time.Millisecond
	transcribeMax = 45 * time.Second
	// How long the model stays in memory after a sentence: the next one, a
	// correction or a follow-up, often comes at once.
	idleTime = 3 * time.Minute
)

// Service listens to one sentence at a time.
type Service struct {
	options    Options
	sources    []Source
	transcribe func(ctx context.Context, sound []int16, language string) (string, error)

	mu   sync.Mutex
	busy bool
	stop chan struct{} // closed by Stop; nil when not recording

	server *server
}

// New prepares a service. It opens and starts nothing.
func New(o Options) *Service {
	if o.Log == nil {
		o.Log = slog.New(slog.DiscardHandler)
	}
	if o.Changed == nil {
		o.Changed = func(State) {}
	}
	s := &Service{options: o}
	if o.Remote != nil {
		s.sources = append(s.sources, o.Remote)
	}
	s.sources = append(s.sources, pcMicrophone{})
	s.server = newServer(whisper{dir: o.Dir}, idleTime)
	s.transcribe = s.recognize
	return s
}

// recognize asks the process that is already warm, else a new one that reads the
// model first.
func (s *Service) recognize(ctx context.Context, sound []int16, language string) (string, error) {
	w := s.whisper()
	if s.server.available() {
		s.server.use(w)
		hint := s.names().Hint(language)
		text, err := s.server.transcribe(ctx, sound, language, hint)
		if err == nil {
			return withoutHint(text, hint), nil
		}
		if ctx.Err() != nil {
			return "", err
		}
		s.options.Log.Warn("whisper-server failed", "err", err)
	}
	return w.transcribe(ctx, sound, language, prompts[languageOf(language)])
}

func (s *Service) names() Names {
	if s.options.Names == nil {
		return Names{}
	}
	return s.options.Names()
}

func (s *Service) whisper() whisper {
	wanted := ""
	if s.options.Model != nil {
		wanted = s.options.Model()
	}
	return whisper{dir: s.options.Dir, path: modelFor(s.options.Dir, wanted, Powerful())}
}

// Installed tells whether whisper and a model are in dir.
func Installed(dir string) bool { return whisper{dir: dir}.available() }

// Available tells whether whisper and a model are installed.
func (s *Service) Available() bool { return whisper{dir: s.options.Dir}.available() }

// Prepare is for the press of the button, when Listen only comes once something
// shows: a microphone that can (it has a method Start) begins at once.
func (s *Service) Prepare() {
	if !s.Available() {
		return
	}
	if s.server.available() {
		s.server.use(s.whisper())
		go func() {
			if err := s.server.warm(); err != nil {
				s.options.Log.Warn("whisper-server did not start", "err", err)
			}
		}()
	}
	for _, source := range s.sources {
		if early, ok := source.(interface{ Start() }); ok {
			early.Start()
		}
	}
}

// Stop ends the recording early: Listen then transcribes what was heard.
func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stop != nil {
		close(s.stop)
		s.stop = nil
	}
}

// Listen records one sentence and returns its text. The language is "fr" or
// "en"; French otherwise. Its errors are *Error.
func (s *Service) Listen(ctx context.Context, language string) (string, error) {
	if !s.Available() {
		return "", &Error{Code: NotInstalled}
	}
	return s.listen(ctx, language)
}

// ListenTo is Listen with this microphone only: no other one takes over.
func (s *Service) ListenTo(ctx context.Context, source Source, language string) (string, error) {
	if !s.Available() {
		return "", &Error{Code: NotInstalled}
	}
	return s.listen(ctx, language, source)
}

// listen uses the usual microphones unless it is given others.
func (s *Service) listen(ctx context.Context, language string, sources ...Source) (string, error) {
	if len(sources) == 0 {
		sources = s.sources
	}
	stop := make(chan struct{})
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		return "", &Error{Code: Busy}
	}
	s.busy, s.stop = true, stop
	s.mu.Unlock()
	defer func() {
		s.options.Changed(State{})
		s.mu.Lock()
		s.busy, s.stop = false, nil
		s.mu.Unlock()
	}()

	sound, source, err := s.record(ctx, stop, sources)
	if err != nil {
		return "", err
	}
	s.options.Changed(State{Status: Transcribing, Source: source})
	ctx, cancel := context.WithTimeout(ctx, transcribeMax)
	defer cancel()
	began := time.Now()
	text, err := s.transcribe(ctx, sound, language)
	if err != nil {
		return "", asError(err)
	}
	text = s.names().Correct(clean(text))
	// Never the text itself: the log is no record of what is said at home.
	s.options.Log.Info("voice", "source", source, "sound", duration(len(sound)),
		"took", time.Since(began).Round(time.Millisecond), "empty", text == "")
	if text == "" {
		return "", &Error{Code: NothingHeard}
	}
	return text, nil
}

func asError(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return &Error{Failed, err}
}

// record tries the microphones in order and returns the part with speech.
func (s *Service) record(ctx context.Context, stop <-chan struct{}, sources []Source) ([]int16, string, error) {
	var last *Error
	opened := false
	for _, source := range sources {
		d, open, err := s.recordFrom(ctx, stop, source)
		opened = opened || open
		if ctx.Err() != nil {
			return nil, "", &Error{Failed, ctx.Err()}
		}
		if d.heard() {
			// Even after an error: half a sentence may be enough.
			return d.speech(), source.Name(), nil
		}
		if err == nil || closed(stop) {
			return nil, "", &Error{NothingHeard, err}
		}
		s.options.Log.Info("microphone not usable", "source", source.Name(), "err", err)
		last = asError(err)
	}
	if last.Code == NoMicrophone && opened {
		// The remote did open: speaking again may work, there is a microphone.
		last = &Error{NothingHeard, last}
	}
	return nil, "", last
}

var errStalled = errors.New("the microphone gives no sound")

// recordFrom records until the sentence ends, the microphone stops or Stop is
// called. An error means that another microphone may do better.
func (s *Service) recordFrom(ctx context.Context, stop <-chan struct{}, source Source) (d *detector, open bool, err error) {
	d = &detector{}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	sounds := make(chan []int16, 16)
	done := make(chan error, 1)
	go func() {
		done <- source.Record(ctx, func(samples []int16) {
			select {
			case sounds <- append([]int16(nil), samples...):
			case <-ctx.Done():
			}
		})
	}()

	watchdog := time.NewTimer(openTime)
	defer watchdog.Stop()
	var shown time.Time
	take := func(samples []int16) (ended bool) {
		open = true
		watchdog.Reset(stallTime)
		level := d.add(samples)
		if now := time.Now(); now.Sub(shown) >= levelInterval {
			shown = now
			s.options.Changed(State{Status: Listening, Source: source.Name(), Level: level})
		}
		return d.ended()
	}
	for {
		select {
		case samples := <-sounds:
			if take(samples) {
				return d, open, nil
			}
		case err := <-done:
			for {
				select {
				case samples := <-sounds:
					take(samples)
				default:
					return d, open, err
				}
			}
		case <-watchdog.C:
			return d, open, errStalled
		case <-stop:
			return d, open, nil
		case <-ctx.Done():
			return d, open, ctx.Err()
		}
	}
}

func closed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func duration(samples int) time.Duration {
	return time.Duration(samples) * time.Second / Rate
}
