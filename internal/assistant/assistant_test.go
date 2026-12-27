package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const fakeKey = "sk-ant-fake-0123456789"

func server(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s
}

func ollama(t *testing.T, h http.HandlerFunc) *Ollama {
	t.Helper()
	o, err := NewOllama(server(t, h).URL, "test:1b")
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func claude(t *testing.T, h http.HandlerFunc) *Claude {
	t.Helper()
	c := NewClaude(fakeKey, "")
	c.base = server(t, h).URL
	return c
}

func groq(t *testing.T, h http.HandlerFunc) *Groq {
	t.Helper()
	g := NewGroq(fakeKey, "")
	g.base = server(t, h).URL
	return g
}

// send writes a body in pieces that ignore lines and characters.
func send(w http.ResponseWriter, body string) {
	for i, size := 0, 1; i < len(body); i, size = i+size, size%7+1 {
		_, _ = io.WriteString(w, body[i:min(i+size, len(body))])
		w.(http.Flusher).Flush()
	}
}

func ollamaBody(reason string, tokens ...string) string {
	var b strings.Builder
	for _, token := range tokens {
		line, _ := json.Marshal(map[string]any{"message": map[string]string{"content": token}})
		b.Write(line)
		b.WriteByte('\n')
	}
	if reason != "" {
		fmt.Fprintf(&b, `{"message":{"content":""},"done":true,"done_reason":%q}`+"\n", reason)
	}
	return b.String()
}

func event(kind string, value any) string {
	data, _ := json.Marshal(value)
	return "event: " + kind + "\ndata: " + string(data) + "\n\n"
}

func claudeBody(reason string, tokens ...string) string {
	b := event("message_start", map[string]any{"type": "message_start"}) +
		event("ping", map[string]any{"type": "ping"}) +
		event("content_block_delta", map[string]any{"type": "content_block_delta",
			"delta": map[string]string{"type": "thinking_delta", "thinking": "hidden"}})
	for _, token := range tokens {
		b += event("content_block_delta", map[string]any{"type": "content_block_delta",
			"delta": map[string]string{"type": "text_delta", "text": token}})
	}
	if reason != "" {
		b += event("message_delta", map[string]any{"type": "message_delta",
			"delta": map[string]string{"stop_reason": reason}}) +
			event("message_stop", map[string]any{"type": "message_stop"})
	}
	return b
}

func groqChunk(delta map[string]any, reason any) string {
	data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": reason}}})
	return "data: " + string(data) + "\n\n"
}

func groqBody(reason string, tokens ...string) string {
	b := groqChunk(map[string]any{"role": "assistant", "content": nil}, nil)
	for _, token := range tokens {
		b += groqChunk(map[string]any{"content": token}, nil)
	}
	if reason != "" {
		b += groqChunk(map[string]any{}, reason) + "data: [DONE]\n\n"
	}
	return b
}

// engines gives each engine, answering with the same tokens.
func engines(t *testing.T, reason string, tokens ...string) map[string]Engine {
	t.Helper()
	claudeReason := map[string]string{"stop": "end_turn", "length": "max_tokens"}[reason]
	return map[string]Engine{
		"ollama": ollama(t, func(w http.ResponseWriter, _ *http.Request) { send(w, ollamaBody(reason, tokens...)) }),
		"claude": claude(t, func(w http.ResponseWriter, _ *http.Request) { send(w, claudeBody(claudeReason, tokens...)) }),
		"groq":   groq(t, func(w http.ResponseWriter, _ *http.Request) { send(w, groqBody(reason, tokens...)) }),
	}
}

func TestStream(t *testing.T) {
	for name, e := range engines(t, "stop", "<th", "ink>hum", "</think>", "**Pa", "ris** est la capitale ", "de la France. É", "té.") {
		var seen []string
		answer, err := e.Ask(context.Background(), Question{Text: "?"}, func(s string) { seen = append(seen, s) })
		const want = "Paris est la capitale de la France. Été."
		if err != nil || answer.Text != want || answer.Truncated {
			t.Errorf("%s: %+v, %v", name, answer, err)
		}
		if len(seen) < 2 || seen[len(seen)-1] != want {
			t.Errorf("%s: shown %q", name, seen)
		}
		for _, s := range seen {
			if strings.ContainsAny(s, "<*") || strings.Contains(s, "hum") || !utf8.ValidString(s) {
				t.Errorf("%s: shown %q", name, s)
			}
		}
	}
}

func TestInterrupted(t *testing.T) {
	for name, e := range engines(t, "", "Début") {
		answer, err := e.Ask(context.Background(), Question{Text: "?"}, nil)
		if CodeOf(err) != Failed || answer.Text != "Début" {
			t.Errorf("%s: %+v, %v", name, answer, err)
		}
	}
}

func TestTooLong(t *testing.T) {
	tokens := slices.Repeat([]string{"Une phrase de plus. "}, 200)
	for name, e := range engines(t, "stop", tokens...) {
		answer, err := e.Ask(context.Background(), Question{Text: "?"}, func(s string) {
			if utf8.RuneCountInString(s) > maxAnswer {
				t.Errorf("%s: %d characters shown", name, utf8.RuneCountInString(s))
			}
		})
		if err != nil || !answer.Truncated || !strings.HasSuffix(answer.Text, "plus.…") {
			t.Errorf("%s: %+v, %v", name, answer, err)
		}
	}
	for name, e := range engines(t, "length", "Une phrase entière. Une autre coup") {
		answer, err := e.Ask(context.Background(), Question{Text: "?"}, nil)
		if err != nil || !answer.Truncated || answer.Text != "Une phrase entière.…" {
			t.Errorf("%s: %+v, %v", name, answer, err)
		}
	}
}

func TestEmptyAnswer(t *testing.T) {
	for name, e := range engines(t, "stop", "<think>only that</think>") {
		if _, err := e.Ask(context.Background(), Question{Text: "?"}, nil); CodeOf(err) != Failed {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := e.Ask(context.Background(), Question{Text: "  "}, nil); CodeOf(err) != Failed {
			t.Errorf("%s, no question: %v", name, err)
		}
	}
}

// hang sends a start, then nothing until the client leaves.
func hang(start string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // else the departure goes unnoticed
		send(w, start)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
}

func TestCancelAndTimeout(t *testing.T) {
	o := ollama(t, hang(ollamaBody("", "Début")))
	c := claude(t, hang(claudeBody("", "Début")))
	g := groq(t, hang(groqBody("", "Début")))
	for name, e := range map[string]Engine{"ollama": o, "claude": c, "groq": g} {
		ctx, cancel := context.WithCancel(context.Background())
		answer, err := e.Ask(ctx, Question{Text: "?"}, func(string) { cancel() })
		cancel()
		if !errors.Is(err, context.Canceled) || answer.Text != "Début" {
			t.Errorf("%s cancelled: %+v, %v", name, answer, err)
		}
	}
	short := 50 * time.Millisecond
	for name, l := range map[string]limits{
		"first": {first: short, idle: time.Minute, total: time.Minute},
		"idle":  {first: time.Minute, idle: short, total: time.Minute},
		"total": {first: time.Minute, idle: time.Minute, total: short},
	} {
		start := ""
		if name != "first" {
			start = ollamaBody("", "Début")
		}
		slow := ollama(t, hang(start))
		slow.limits = l
		if _, err := slow.Ask(context.Background(), Question{Text: "?"}, nil); CodeOf(err) != Timeout {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOllamaStatus(t *testing.T) {
	tags := func(w http.ResponseWriter, _ *http.Request) {
		send(w, `{"models":[{"name":"test:1b"},{"name":"other:latest"}]}`)
	}
	o := ollama(t, tags)
	if got := o.Status(context.Background()); got != Ready {
		t.Error("ready:", got)
	}
	if names, err := o.Models(context.Background()); err != nil || !slices.Equal(names, []string{"other:latest", "test:1b"}) {
		t.Error(names, err)
	}
	o.model = "other"
	if got := o.Status(context.Background()); got != Ready {
		t.Error("latest:", got)
	}
	o.model = "absent"
	if got := o.Status(context.Background()); got != ModelMissing {
		t.Error("absent:", got)
	}

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	o.base = gone.URL
	for installed, want := range map[bool]Code{true: NotRunning, false: NotInstalled} {
		o.installed = func() bool { return installed }
		if got := o.Status(context.Background()); got != want {
			t.Error(got, "instead of", want)
		}
		if _, err := o.Ask(context.Background(), Question{Text: "?"}, nil); CodeOf(err) != want {
			t.Error(err, "instead of", want)
		}
	}
	o.base = "http://nowhere.invalid:11434"
	if got := o.Status(context.Background()); got != Offline {
		t.Error("remote:", got)
	}

	missing := ollama(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		send(w, `{"error":"model 'test:1b' not found"}`)
	})
	if _, err := missing.Ask(context.Background(), Question{Text: "?"}, nil); CodeOf(err) != ModelMissing {
		t.Error(err)
	}
	broken := ollama(t, func(w http.ResponseWriter, _ *http.Request) { send(w, `{"error":"out of memory"}`+"\n") })
	if _, err := broken.Ask(context.Background(), Question{Text: "?"}, nil); CodeOf(err) != Failed {
		t.Error(err)
	}
}

func TestClaudeStatus(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   Code
	}{
		{401, `{"type":"authentication_error","message":"invalid x-api-key ` + fakeKey + `"}`, KeyRefused},
		{403, `{"type":"permission_error","message":"no"}`, KeyRefused},
		{404, `{"type":"not_found_error","message":"model"}`, ModelMissing},
		{402, `{"type":"billing_error","message":"pay"}`, Quota},
		{400, `{"type":"invalid_request_error","message":"Your credit balance is too low"}`, Quota},
		{429, `{"type":"rate_limit_error","message":"x","details":{"error_code":"enforced_spend_limit_reached"}}`, Quota},
		{429, `{"type":"rate_limit_error","message":"slow down"}`, RateLimited},
		{529, `{"type":"overloaded_error","message":"busy"}`, RateLimited},
		{500, `{"type":"api_error","message":"` + fakeKey + `"}`, Failed},
	}
	for _, test := range cases {
		c := claude(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
			send(w, `{"type":"error","error":`+test.body+`}`)
		})
		if got := c.Status(context.Background()); got != test.want {
			t.Errorf("status %d: %s instead of %s", test.status, got, test.want)
		}
		_, err := c.Ask(context.Background(), Question{Text: "?"}, nil)
		if CodeOf(err) != test.want || strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, errors.Unwrap(err)), fakeKey) {
			t.Errorf("status %d: %v", test.status, err)
		}
	}

	ready := claude(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models/"+DefaultClaudeModel || r.Header.Get("X-Api-Key") != fakeKey ||
			r.Header.Get("Anthropic-Version") == "" {
			w.WriteHeader(http.StatusTeapot)
		}
	})
	if got := ready.Status(context.Background()); got != Ready {
		t.Error("ready:", got)
	}
	for _, format := range []string{"%v", "%+v", "%#v"} {
		if s := fmt.Sprintf(format+" "+format, ready, *ready); strings.Contains(s, fakeKey) {
			t.Error("the key shows:", s)
		}
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	ready.base = gone.URL
	if got := ready.Status(context.Background()); got != Offline {
		t.Error("offline:", got)
	}
	if _, err := ready.Ask(context.Background(), Question{Text: "?"}, nil); CodeOf(err) != Offline {
		t.Error(err)
	}
	none := NewClaude("  ", "")
	if got := none.Status(context.Background()); got != KeyMissing {
		t.Error(got)
	}
	if _, err := none.Ask(context.Background(), Question{Text: "?"}, nil); CodeOf(err) != KeyMissing {
		t.Error(err)
	}
}

func TestClaudeStreamErrors(t *testing.T) {
	for kind, want := range map[string]Code{"overloaded_error": RateLimited, "api_error": Failed} {
		c := claude(t, func(w http.ResponseWriter, _ *http.Request) {
			send(w, claudeBody("", "Début")+event("error", map[string]any{"type": "error",
				"error": map[string]string{"type": kind, "message": fakeKey}}))
		})
		_, err := c.Ask(context.Background(), Question{Text: "?"}, nil)
		if CodeOf(err) != want || strings.Contains(err.Error(), fakeKey) {
			t.Error(kind, err)
		}
	}
	c := claude(t, func(w http.ResponseWriter, _ *http.Request) { send(w, claudeBody("refusal", "Non")) })
	shown := "?"
	answer, err := c.Ask(context.Background(), Question{Text: "?"}, func(s string) { shown = s })
	if CodeOf(err) != Refused || answer.Text != "" || shown != "" {
		t.Error(answer, shown, err)
	}
}

func TestRedirectKeepsKey(t *testing.T) {
	other := server(t, func(http.ResponseWriter, *http.Request) { t.Error("followed") })
	c := claude(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	if got := c.Status(context.Background()); got != Offline {
		t.Error(got)
	}
}

type sent struct {
	Model     string         `json:"model"`
	System    string         `json:"system"`
	Messages  []message      `json:"messages"`
	Stream    bool           `json:"stream"`
	Thinking  map[string]any `json:"thinking"`
	MaxTokens int            `json:"max_tokens"`
}

func TestRequest(t *testing.T) {
	q := Question{Text: strings.Repeat("é", 2*maxQuestion), Language: "en",
		Facts: Facts{More: []Fact{{"City", "Lyon"}, {"Weather", "rain,\n 8 °C"}}}}
	for i := range 10 {
		q.History = append(q.History, Turn{fmt.Sprint("q", i), fmt.Sprint("a", i)})
	}
	q.History[8].Answer = "" // a question that failed
	got := make(chan sent, 1)
	record := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var s sent
			if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
				t.Error(err)
			}
			got <- s
			send(w, body)
		}
	}

	c := claude(t, record(claudeBody("end_turn", "ok")))
	if _, err := c.Ask(context.Background(), q, nil); err != nil {
		t.Fatal(err)
	}
	s := <-got
	if s.Model != DefaultClaudeModel || !s.Stream || s.Thinking["type"] != "disabled" || s.MaxTokens != 1024 {
		t.Errorf("%+v", s)
	}
	if !strings.Contains(s.System, "English") || len(s.Messages) != 11 || s.Messages[0].Content != "q4" {
		t.Errorf("%+v", s)
	}
	last := s.Messages[len(s.Messages)-1].Content
	if !strings.HasPrefix(last, "[City: Lyon ; Weather: rain, 8 °C]\n") || strings.Count(last, "é") != maxQuestion {
		t.Error(last)
	}

	larger := NewClaude(fakeKey, "claude-sonnet-5-6")
	larger.base = c.base
	if _, err := larger.Ask(context.Background(), q, nil); err != nil {
		t.Fatal(err)
	}
	if s = <-got; s.Thinking != nil || s.MaxTokens != 4096 {
		t.Errorf("%+v", s)
	}

	o := ollama(t, record(ollamaBody("stop", "ok")))
	q.Language = "de"
	if _, err := o.Ask(context.Background(), q, nil); err != nil {
		t.Fatal(err)
	}
	s = <-got
	if len(s.Messages) != 12 || s.Messages[0].Role != "system" || !strings.Contains(s.Messages[0].Content, "français") {
		t.Errorf("%+v", s)
	}
}

func TestAddress(t *testing.T) {
	for address, want := range map[string]string{
		"":                       DefaultOllamaAddress,
		"127.0.0.1:11434":        "http://127.0.0.1:11434",
		" http://localhost:80/ ": "http://localhost:80",
		"https://my-server.lan":  "https://my-server.lan",
		"http://[::1]:11434":     "http://[::1]:11434",
	} {
		if got, err := parseAddress(address); got != want || err != nil {
			t.Errorf("%q: %q, %v", address, got, err)
		}
	}
	for _, address := range []string{
		"file:///etc", "ftp://host", "http://", "http://user:pw@host", "http://host/path",
		"http://host?x=1", "http://host#f", "http://host:0", "http://host:99999", "http://a b", "http://-x",
	} {
		if _, err := NewOllama(address, ""); err == nil {
			t.Errorf("%q was accepted", address)
		}
	}
	if _, err := NewOllama("", "bad name"); err == nil {
		t.Error("a bad model name was accepted")
	}
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{
		"## Titre\n\n\n- un\n* deux":             "Titre\n• un\n• deux",
		"C'est *très* _bien_ `ici`.":             "C'est très bien ici.",
		"3 * 4 = 12 et 3*4*5, mon_nom_long":      "3 * 4 = 12 et 3*4*5, mon_nom_long",
		"Voir [ce site](https://example.com).":   "Voir ce site.",
		"```\ncode\n```":                         "code",
		"a\n---\nb":                              "a\nb",
		"reste de réflexion</think>Oui.":         "Oui.",
		"Oui. <thinking>et si":                   "Oui.",
		"Il fait -5 °C, soit moins que 3 < 4 ok": "Il fait -5 °C, soit moins que 3 < 4 ok",
		"Un **mot": "Un mot",
	} {
		if got := clean(in); got != want {
			t.Errorf("%q: %q instead of %q", in, got, want)
		}
	}
}
