// Package assistant answers basic questions asked from the sofa, with a model
// that runs on this PC (Ollama) or with the Claude API. What a model writes is
// only ever shown: it has no tool and can do nothing.
package assistant

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Code says why the assistant can or cannot answer. The frontend translates it.
type Code string

// The codes are a closed set.
const (
	Ready        Code = "ready"
	NotInstalled Code = "not_installed" // Ollama is not on this PC
	NotRunning   Code = "not_running"   // Ollama is installed but does not answer
	ModelMissing Code = "model_missing" // not downloaded, or unknown to the API
	KeyMissing   Code = "key_missing"
	KeyRefused   Code = "key_refused"
	RateLimited  Code = "rate_limited" // too many questions, or an overloaded service
	Quota        Code = "quota"        // credit or spend limit reached
	Offline      Code = "offline"      // the service cannot be reached
	Timeout      Code = "timeout"      // the answer did not come in time
	Refused      Code = "refused"      // the model declined to answer
	Failed       Code = "failed"       // anything else
)

// Error is why a question got no complete answer. Its text is for the log only,
// and never holds the key.
type Error struct {
	Code  Code
	cause error
}

func (e *Error) Error() string {
	if e.cause == nil {
		return "assistant: " + string(e.Code)
	}
	return "assistant: " + string(e.Code) + ": " + e.cause.Error()
}

// Unwrap gives the cause.
func (e *Error) Unwrap() error { return e.cause }

// CodeOf is the code of an error of Ask, Ready when there is none.
func CodeOf(err error) Code {
	var e *Error
	switch {
	case err == nil:
		return Ready
	case errors.As(err, &e):
		return e.Code
	}
	return Failed
}

// Turn is an earlier question and its answer.
type Turn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Facts is what the caller knows and the model cannot. Empty ones are left out.
type Facts struct {
	Date    string `json:"date"`
	Time    string `json:"time"`
	City    string `json:"city"`
	Weather string `json:"weather"`
}

// Question is what to answer.
type Question struct {
	Text     string
	Language string // "fr" or "en"; French otherwise
	History  []Turn // the oldest first; only the last ones are sent
	Facts    Facts
}

// Answer is what the model said, as plain text.
type Answer struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"` // it was cut, and ends with "…"
}

// Engine is a model that can be asked.
type Engine interface {
	// Status says whether a question can be asked now.
	Status(ctx context.Context) Code
	// Ask answers. While the answer comes, onText (which may be nil) receives
	// the whole text so far, which replaces the previous one. It is called
	// from the goroutine of Ask. After an error, the answer holds what came
	// before it. Cancelling ctx gives the error of ctx, else it is an *Error.
	Ask(ctx context.Context, q Question, onText func(string)) (Answer, error)
}

const (
	maxHistory  = 6    // exchanges
	maxQuestion = 1000 // characters
	maxAnswer   = 1200 // characters: more cannot be read on a TV
	maxFact     = 200
	maxBody     = 1 << 20
	maxStream   = 8 << 20 // thinking and framing are far longer than the answer
	probeTime   = 5 * time.Second
)

// limits bound the time an answer may take.
type limits struct {
	first time.Duration // until the first token
	idle  time.Duration // between two tokens
	total time.Duration
}

var errSlow = errors.New("no answer in time")

var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,127}$`)

func newHTTPClient() *http.Client {
	return &http.Client{
		// The key and the questions must only go to the chosen address.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("unexpected redirection")
		},
	}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

var prompts = map[string]string{
	"fr": "Tu es l'assistant d'un téléviseur. Ta réponse est lue à trois mètres : réponds en français, " +
		"en une à trois phrases courtes et simples. Texte brut uniquement : pas de Markdown, pas de listes, " +
		"pas de titres, pas d'émojis. Réponds directement aux questions de culture générale, de calcul, de " +
		"cuisine ou de langue avec ce que tu sais. Si tu ne sais pas ou si tu n'es pas sûr, dis-le au lieu d'inventer. " +
		"Tu n'as ni Internet ni actualités en direct : pour les nouvelles, les résultats sportifs, les prix " +
		"ou les programmes, dis que tu ne peux pas le savoir. Tu ne peux rien faire sur l'appareil. " +
		"Les informations entre crochets viennent du téléviseur et sont exactes : n'en parle que si la " +
		"question les concerne.",
	"en": "You are the assistant of a television. Your answer is read from three metres away: reply in " +
		"English, in one to three short and simple sentences. Plain text only: no Markdown, no lists, no " +
		"headings, no emojis. Answer questions of general knowledge, sums, cooking or languages directly with " +
		"what you know. If you do not know or are not sure, say so instead of making something up. " +
		"You have neither the Internet nor live news: for news, sports results, prices or TV listings, say " +
		"that you cannot know. You cannot do anything on the device. Information between square brackets " +
		"comes from the television and is accurate: mention it only if the question is about it.",
}

// conversation is the system prompt and the messages to send. The facts go with
// the last question, so that what precedes it stays the same from a question to
// the next and a local model does not read it all again.
func conversation(q Question) (system string, messages []message) {
	language := q.Language
	if prompts[language] == "" {
		language = "fr"
	}
	history := q.History[max(0, len(q.History)-maxHistory):]
	for _, t := range history {
		question, answer := clip(t.Question, maxQuestion), clip(t.Answer, maxAnswer)
		if question == "" || answer == "" {
			continue // the APIs want alternating, non empty messages
		}
		messages = append(messages, message{"user", question}, message{"assistant", answer})
	}
	last := clip(q.Text, maxQuestion)
	if facts := describe(q.Facts, language); facts != "" {
		last = "[" + facts + "]\n" + last
	}
	return prompts[language], append(messages, message{"user", last})
}

func describe(f Facts, language string) string {
	labels := [4]string{"Date", "Heure", "Ville", "Météo"}
	separator := " : "
	if language == "en" {
		labels, separator = [4]string{"Date", "Time", "City", "Weather"}, ": "
	}
	var parts []string
	for i, value := range [4]string{f.Date, f.Time, f.City, f.Weather} {
		if value = clip(strings.Join(strings.Fields(value), " "), maxFact); value != "" {
			parts = append(parts, labels[i]+separator+value)
		}
	}
	return strings.Join(parts, " ; ")
}

// clip trims a text and keeps at most n characters of it.
func clip(s string, n int) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// writer gathers the tokens of an answer and shows it as it grows.
type writer struct {
	onText    func(string)
	alive     func() // a token came
	raw       strings.Builder
	text      string
	truncated bool
}

// add takes more of the answer and reports whether to read on.
func (w *writer) add(token string) bool {
	w.alive()
	if token == "" {
		return true
	}
	w.raw.WriteString(token)
	text := clean(w.raw.String())
	if utf8.RuneCountInString(text) > maxAnswer {
		w.cut(text)
		return false
	}
	// A very long reasoning must not be cleaned again and again forever.
	if w.raw.Len() > maxBody/4 {
		w.cut(text)
		return false
	}
	w.show(text)
	return true
}

// cut ends the answer before its end, at a sentence when one is near.
func (w *writer) cut(text string) {
	w.truncated = true
	if text == "" {
		return
	}
	runes := []rune(text)
	runes = runes[:min(len(runes), maxAnswer-1)]
	end := -1
	for i := len(runes) - 1; i >= len(runes)/2; i-- {
		if strings.ContainsRune(".!?", runes[i]) && (i+1 == len(runes) || runes[i+1] == ' ' || runes[i+1] == '\n') {
			end = i + 1
			break
		}
	}
	if end > 0 {
		runes = runes[:end]
	}
	w.show(strings.TrimSpace(string(runes)) + "…")
}

func (w *writer) show(text string) {
	if text == w.text {
		return
	}
	w.text = text
	if w.onText != nil {
		w.onText(text)
	}
}

// ask runs stream under the time limits. stream sends the question and gives
// every token to the writer.
func ask(ctx context.Context, q Question, onText func(string), l limits,
	stream func(context.Context, *writer) error) (Answer, error) {
	if strings.TrimSpace(q.Text) == "" {
		return Answer{}, &Error{Failed, errors.New("empty question")}
	}
	limited, stop := context.WithTimeoutCause(ctx, l.total, errSlow)
	defer stop()
	limited, cancel := context.WithCancelCause(limited)
	defer cancel(nil)
	timer := time.AfterFunc(l.first, func() { cancel(errSlow) })
	defer timer.Stop()

	w := &writer{onText: onText, alive: func() { timer.Reset(l.idle) }}
	err := stream(limited, w)
	switch {
	case ctx.Err() != nil:
		err = ctx.Err()
	case err != nil && errors.Is(context.Cause(limited), errSlow):
		err = &Error{Timeout, errSlow}
	case err == nil && w.text == "":
		err = &Error{Failed, errors.New("empty answer")}
	}
	return Answer{Text: w.text, Truncated: w.truncated}, err
}
