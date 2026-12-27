package assistant

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
)

// The engines that a Settings names.
const (
	engineOllama = "ollama"
	engineClaude = "claude"
	engineGroq   = "groq"
)

const (
	maxTurns = 20
	// changeEvery spaces the notices while an answer comes.
	changeEvery = 150 * time.Millisecond
	startWait   = 20 * time.Second
	startProbe  = 500 * time.Millisecond
)

// The reasons why Ask takes no question.
var (
	ErrBusy  = errors.New("assistant: a question is being answered")
	ErrEmpty = errors.New("assistant: empty question")
)

// KeyFile names the encrypted file of the key of an engine.
func KeyFile(engine string) string { return engine + ".key" }

// Settings are what the user chose. Empty fields mean the defaults.
type Settings struct {
	Engine      string // "ollama" unless "claude" or "groq"
	Address     string // of Ollama
	Model       string // of Ollama
	ClaudeModel string
	GroqModel   string
}

// remote tells that the questions leave the home.
func (s Settings) remote() bool { return s.Engine == engineClaude || s.Engine == engineGroq }

// Exchange is a question and what was answered to it so far.
type Exchange struct {
	Question  string `json:"question"`
	Answer    string `json:"answer"`
	Truncated bool   `json:"truncated"`
}

// State is what a screen shows.
type State struct {
	Turns []Exchange `json:"turns"` // never null, the oldest first
	Busy  bool       `json:"busy"`  // the last one is being answered
	// Code says why the last question got no complete answer, "" if none.
	Code   Code   `json:"code"`
	Engine string `json:"engine"`
	Model  string `json:"model"` // of that engine, to tell how to get it
	// Of the last question; see Answer.
	Choices  []Choice `json:"choices"` // never null
	Launched string   `json:"launched"`
	// StandIn is the model of Ollama that took over the last question because
	// Groq could not answer, "" if none did.
	StandIn string `json:"standIn"`
}

type turn struct {
	Exchange
	complete bool // only those are sent as history
}

// Voice reads an answer aloud as it comes. Its methods return at once.
type Voice interface {
	Follow(text string) // the whole text so far
	End(text string)    // nothing comes after it
	Stop()
}

// Session holds a conversation and answers one question at a time. Its methods
// can be called from any goroutine.
type Session struct {
	settings func() Settings
	key      func(engine string) string
	log      *slog.Logger
	changed  func()
	// Tools gives those of a question. It may be nil, and is set before any use.
	Tools func(question, language string) Toolbox
	// Aloud gives the voice for the next answer, or nil. It may be nil itself, and
	// is set before any use.
	Aloud func(language string) Voice

	// Replaced by the tests.
	engine      func(Settings, string) (Engine, error)
	start       func(host string) error
	wait, probe time.Duration
	between     time.Duration

	mu       sync.Mutex
	turns    []turn
	busy     bool
	code     Code
	choices  []Choice
	started  string // by the last question
	standIn  string // see State
	run      int    // of the question being answered; an older one is ignored
	cancel   context.CancelFunc
	told     time.Time   // of the last notice
	pending  *time.Timer // the notice to come
	warmed   Settings    // that Warm has made ready, and when
	warmedAt time.Time
	voice    Voice // of the last answer, which may outlast it; or nil
}

// NewSession takes where to read the settings and the key of an engine, which are
// read at each question. changed, which may be nil, is called after each change
// of State, from any goroutine; while an answer comes, about 7 times a second at
// most.
func NewSession(settings func() Settings, key func(engine string) string, log *slog.Logger, changed func()) *Session {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	if changed == nil {
		changed = func() {}
	}
	return &Session{
		settings: settings, key: key, log: log, changed: changed,
		engine: newEngine, start: startOllama,
		wait: startWait, probe: startProbe, between: changeEvery,
	}
}

func newEngine(s Settings, key string) (Engine, error) {
	switch s.Engine {
	case engineClaude:
		return NewClaude(key, s.ClaudeModel), nil
	case engineGroq:
		return NewGroq(key, s.GroqModel), nil
	}
	return NewOllama(s.Address, s.Model)
}

// State is a copy of where the conversation is.
func (s *Session) State() State {
	settings := s.settings()
	engine, model, preset := engineOllama, settings.Model, DefaultOllamaModel
	switch settings.Engine {
	case engineClaude:
		engine, model, preset = engineClaude, settings.ClaudeModel, DefaultClaudeModel
	case engineGroq:
		engine, model, preset = engineGroq, settings.GroqModel, DefaultGroqModel
	}
	if !modelName.MatchString(model) {
		model = preset
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	turns := make([]Exchange, len(s.turns))
	for i, t := range s.turns {
		turns[i] = t.Exchange
	}
	return State{
		Turns: turns, Busy: s.busy, Code: s.code, Engine: engine, Model: model,
		Choices: append([]Choice{}, s.choices...), Launched: s.started, StandIn: s.standIn,
	}
}

// Ask takes a question and returns at once: the answer comes in the background,
// until ctx is cancelled, which must therefore last as long as the answer.
func (s *Session) Ask(ctx context.Context, text, language string, facts Facts) error {
	text = clip(text, maxQuestion)
	if text == "" {
		return ErrEmpty
	}
	var tools Toolbox
	if s.Tools != nil {
		tools = s.Tools(text, language)
	}
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		return ErrBusy
	}
	// A question that got no answer at all is not worth keeping.
	s.turns = slices.DeleteFunc(s.turns, func(t turn) bool { return t.Answer == "" })
	question := Question{Text: text, Language: language, Facts: facts, Tools: tools}
	for _, t := range s.turns {
		if t.complete {
			question.History = append(question.History, Turn{t.Question, t.Answer})
		}
	}
	s.turns = append(s.turns, turn{Exchange: Exchange{Question: text}})
	if extra := len(s.turns) - maxTurns; extra > 0 {
		s.turns = slices.Delete(s.turns, 0, extra)
	}
	ctx, s.cancel = context.WithCancel(ctx)
	s.run++
	s.busy, s.code, s.told = true, "", time.Now()
	s.choices, s.started, s.standIn = nil, "", ""
	run := s.run
	s.hush()
	if s.Aloud != nil {
		s.voice = s.Aloud(language)
	}
	s.mu.Unlock()

	s.changed()
	go s.answer(ctx, run, question)
	return nil
}

func (s *Session) answer(ctx context.Context, run int, q Question) {
	settings := s.settings()
	engine, err := s.engine(settings, s.key(settings.Engine))
	var answer Answer
	if err == nil {
		if !settings.remote() {
			s.wake(ctx, engine, settings.Address)
		}
		if err = ctx.Err(); err == nil {
			answer, err = engine.Ask(ctx, q, func(text string) { s.stream(run, text) })
		}
	}
	if settings.Engine == engineGroq && answer.Text == "" && ctx.Err() == nil {
		switch CodeOf(err) {
		case Quota, RateLimited, Offline:
			if other, ok := s.replace(ctx, run, settings, q, err); ok {
				answer, err = other, nil
			}
		}
	}

	s.mu.Lock()
	if run != s.run || !s.busy { // stopped or cleared
		s.mu.Unlock()
		return
	}
	switch {
	case ctx.Err() != nil: // the program is closing
		s.interrupt()
	case err != nil:
		code := CodeOf(err)
		s.finish(answer.Text, answer.Text != "", false)
		s.hush()
		s.code = code
		s.log.Warn("assistant: no complete answer", "engine", settings.Engine, "code", code, "error", err)
	default:
		// "I start this film" in the history would teach the model to say so
		// rather than to call the tool.
		acted := answer.Launched != "" || len(answer.Choices) > 0
		s.finish(answer.Text, answer.Truncated, !acted)
		s.choices, s.started = answer.Choices, answer.Launched
		if s.voice != nil && answer.Launched == "" {
			s.voice.End(answer.Text)
		} else {
			s.hush() // what was started has its own sound
		}
	}
	s.mu.Unlock()
	s.changed()
}

// replace asks the model of Ollama what Groq could not answer because of cause, if
// that model is there. Nothing was started yet: that would have ended the question.
func (s *Session) replace(ctx context.Context, run int, settings Settings, q Question, cause error) (Answer, bool) {
	settings.Engine = engineOllama
	engine, err := s.engine(settings, "")
	if err != nil {
		return Answer{}, false
	}
	s.wake(ctx, engine, settings.Address)
	if engine.Status(ctx) != Ready {
		return Answer{}, false
	}
	model := settings.Model
	if model == "" {
		model = DefaultOllamaModel
	}
	s.log.Info("assistant: Ollama answers instead of Groq", "model", model, "cause", cause)
	s.mu.Lock()
	if run == s.run {
		s.standIn = model
	}
	s.mu.Unlock()
	if s.Tools != nil { // those of the first try remember what it did
		q.Tools = s.Tools(q.Text, q.Language)
	}
	answer, err := engine.Ask(ctx, q, func(text string) { s.stream(run, text) })
	if err == nil {
		return answer, true
	}
	s.log.Warn("assistant: no answer from Ollama either", "error", err)
	s.stream(run, "") // the reason of Groq is shown instead
	s.mu.Lock()
	if run == s.run {
		s.standIn = ""
	}
	s.mu.Unlock()
	return Answer{}, false
}

// wake starts the Ollama of this PC if it does not run, and waits for it. What
// fails here shows when the question is asked.
func (s *Session) wake(ctx context.Context, engine Engine, address string) {
	// Only an installed Ollama of this PC can be "not running".
	if engine.Status(ctx) != NotRunning || ctx.Err() != nil {
		return
	}
	base, err := parseAddress(address)
	if err != nil {
		return
	}
	if err := s.start(listen(base)); err != nil {
		s.log.Warn("assistant: cannot start Ollama", "error", err)
		return
	}
	s.log.Info("assistant: Ollama started")
	limited, stop := context.WithTimeout(ctx, s.wait)
	defer stop()
	tick := time.NewTicker(s.probe)
	defer tick.Stop()
	for {
		select {
		case <-limited.Done():
			return
		case <-tick.C:
		}
		if engine.Status(limited) != NotRunning {
			return
		}
	}
}

// stream keeps the text so far and tells of it, but not too often.
func (s *Session) stream(run int, text string) {
	s.mu.Lock()
	if run != s.run || !s.busy || len(s.turns) == 0 {
		s.mu.Unlock()
		return
	}
	s.turns[len(s.turns)-1].Answer = text
	if s.voice != nil {
		s.voice.Follow(text)
	}
	left := s.between - time.Since(s.told)
	if left > 0 {
		if s.pending == nil {
			var timer *time.Timer
			timer = time.AfterFunc(left, func() { s.later(&timer) })
			s.pending = timer
		}
		s.mu.Unlock()
		return
	}
	s.quiet()
	s.told = time.Now()
	s.mu.Unlock()
	s.changed()
}

// later tells of the text that came too soon after the last notice. The timer
// is read under the lock that was held while it was written.
func (s *Session) later(timer **time.Timer) {
	s.mu.Lock()
	if s.pending == nil || s.pending != *timer {
		s.mu.Unlock()
		return
	}
	s.pending, s.told = nil, time.Now()
	s.mu.Unlock()
	s.changed()
}

// quiet forgets the notice to come. The lock is held.
func (s *Session) quiet() {
	if s.pending != nil {
		s.pending.Stop()
		s.pending = nil
	}
}

// finish ends the question being answered. The lock is held.
func (s *Session) finish(text string, truncated, complete bool) {
	s.quiet()
	s.busy = false
	s.cancel()
	if len(s.turns) == 0 {
		return
	}
	last := &s.turns[len(s.turns)-1]
	if truncated && text != "" && !strings.HasSuffix(text, "…") {
		text += "…"
	}
	last.Answer, last.Truncated, last.complete = text, truncated, complete
}

// hush stops the voice. The lock is held.
func (s *Session) hush() {
	if s.voice != nil {
		s.voice.Stop()
		s.voice = nil
	}
}

// Hush stops reading the last answer aloud, but goes on writing it.
func (s *Session) Hush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hush()
}

// interrupt ends the question before its answer: what came of it stays on
// screen, and nothing if nothing came. The lock is held.
func (s *Session) interrupt() {
	s.hush()
	n := len(s.turns)
	if n > 0 && s.turns[n-1].Answer != "" {
		s.finish(s.turns[n-1].Answer, true, false)
		return
	}
	s.turns = s.turns[:max(0, n-1)]
	s.quiet()
	s.busy = false
	s.cancel()
}

// Stop gives up the answer being written, if any.
func (s *Session) Stop() {
	s.mu.Lock()
	s.hush() // it may still read an answer that is complete
	if !s.busy {
		s.mu.Unlock()
		return
	}
	s.interrupt()
	s.mu.Unlock()
	s.changed()
}

// Clear forgets the conversation.
func (s *Session) Clear() {
	s.mu.Lock()
	s.hush()
	if s.busy {
		s.quiet()
		s.busy = false
		s.cancel()
	}
	s.turns, s.code, s.choices, s.started, s.standIn = nil, "", nil, "", ""
	s.mu.Unlock()
	s.changed()
}
