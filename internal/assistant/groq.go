package assistant

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

// DefaultGroqModel is the most capable of those that Groq does not call a preview.
const DefaultGroqModel = "openai/gpt-oss-120b"

const groqAddress = "https://api.groq.com/openai/v1"

// Groq answers with the API of Groq, on the key of the user. It is free up to a
// number of requests a day.
type Groq struct {
	key    func() string // a function, so that printing a Groq shows no key
	model  string
	base   string
	http   *http.Client
	limits limits
}

// NewGroq takes the key of the user, which may be empty: the status then says so.
// An empty or invalid model means the default one.
func NewGroq(key, model string) *Groq {
	key = strings.TrimSpace(key)
	if !modelName.MatchString(model) {
		model = DefaultGroqModel
	}
	return &Groq{
		key: func() string { return key }, model: model, base: groqAddress, http: newHTTPClient(),
		limits: limits{first: 20 * time.Second, idle: 20 * time.Second, total: 60 * time.Second},
	}
}

func (g *Groq) request(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, g.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, &Error{Failed, err}
	}
	request.Header.Set("Authorization", "Bearer "+g.key())
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := g.http.Do(request)
	if err != nil {
		return nil, &Error{Offline, g.scrub(err.Error())}
	}
	return response, nil
}

// scrub removes the key from a text that goes to the log.
func (g *Groq) scrub(text string) error {
	if key := g.key(); key != "" {
		text = strings.ReplaceAll(text, key, "(key)")
	}
	return errors.New(clip(text, 2*maxFact))
}

type groqError struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// errBadCall is a call that the model wrote badly, which Groq refuses to pass on.
var errBadCall = errors.New("the model made an unreadable call")

// failure classifies an error of the API. status is 0 for one in a stream. spent
// tells that no request is left for today.
func (g *Groq) failure(status int, e groqError, spent bool) error {
	code := Failed
	limited := status == http.StatusTooManyRequests || e.Code == "rate_limit_exceeded"
	switch {
	case e.Code == "tool_use_failed":
		return errBadCall
	case limited && (spent || strings.Contains(e.Message, "per day")):
		code = Quota
	case limited,
		status == http.StatusRequestEntityTooLarge, // for what is left of this minute
		status == 498, status == http.StatusServiceUnavailable: // overloaded
		code = RateLimited
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		code = KeyRefused
	case status == http.StatusNotFound || e.Code == "model_not_found" || e.Code == "model_decommissioned":
		code = ModelMissing
	}
	return &Error{code, g.scrub(fmt.Sprintf("Groq API %d %s %s: %s", status, e.Type, e.Code, e.Message))}
}

func (g *Groq) refusal(response *http.Response) error {
	var body struct {
		Error groqError `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(&body)
	return g.failure(response.StatusCode, body.Error, response.Header.Get("X-Ratelimit-Remaining-Requests") == "0")
}

// Status implements Engine. It lists the models, so it cannot tell that the quota
// is used up: Ask does.
func (g *Groq) Status(ctx context.Context) Code {
	if g.key() == "" {
		return KeyMissing
	}
	ctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	response, err := g.request(ctx, http.MethodGet, "/models", nil)
	if err != nil {
		return CodeOf(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return CodeOf(g.refusal(response))
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(&list) != nil {
		return Failed
	}
	for _, m := range list.Data {
		if m.ID == g.model {
			return Ready
		}
	}
	return ModelMissing
}

// Ask implements Engine.
func (g *Groq) Ask(ctx context.Context, q Question, onText func(string)) (Answer, error) {
	if g.key() == "" {
		return Answer{}, &Error{Code: KeyMissing}
	}
	return ask(ctx, q, onText, g.limits, func(ctx context.Context, w *writer) error {
		system, messages := conversation(q)
		chat := &groqChat{Groq: g, messages: []any{message{"system", system}}}
		for _, m := range messages {
			chat.messages = append(chat.messages, m)
		}
		if q.Tools != nil {
			for _, tool := range q.Tools.Tools() {
				chat.tools = append(chat.tools, map[string]any{"type": "function", "function": map[string]any{
					"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters,
				}})
			}
		}
		return converse(ctx, chat, q.Tools, w)
	})
}

// Write asks for a document that respects a JSON schema, without any conversation. Only
// some models can: another one is replaced by the default.
func (g *Groq) Write(ctx context.Context, instructions, text, name string, schema map[string]any) ([]byte, error) {
	if g.key() == "" {
		return nil, &Error{Code: KeyMissing}
	}
	model := g.model
	if !strings.HasPrefix(model, "openai/gpt-oss-") {
		model = DefaultGroqModel
	}
	ctx, cancel := context.WithTimeout(ctx, g.limits.total)
	defer cancel()
	body, err := json.Marshal(map[string]any{
		"model": model, "messages": []message{{"system", instructions}, {"user", text}}, "temperature": 0.7,
		"max_completion_tokens": 4096, "reasoning_effort": "low", "include_reasoning": false,
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": name, "strict": true, "schema": schema}},
	})
	if err != nil {
		return nil, &Error{Failed, err}
	}
	response, err := g.request(ctx, http.MethodPost, "/chat/completions", body)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, g.refusal(response)
	}
	var answer struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(&answer); err != nil {
		return nil, &Error{Failed, g.scrub("unreadable answer: " + err.Error())}
	}
	if len(answer.Choices) == 0 || answer.Choices[0].Message.Content == "" {
		return nil, &Error{Failed, errors.New("empty answer")}
	}
	return []byte(answer.Choices[0].Message.Content), nil
}

type groqChat struct {
	*Groq
	messages []any
	tools    []any
}

type groqCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

func (g *groqChat) give(calls []call, results []Result) {
	for i, result := range results {
		g.messages = append(g.messages, map[string]string{"role": "tool", "tool_call_id": calls[i].id, "content": result.Text})
	}
}

func (g *groqChat) next(ctx context.Context, w *writer) ([]call, error) {
	calls, err := g.try(ctx, w)
	if errors.Is(err, errBadCall) { // it seldom does it twice
		w.restart()
		calls, err = g.try(ctx, w)
	}
	if errors.Is(err, errBadCall) {
		err = &Error{Failed, err}
	}
	return calls, err
}

func (g *groqChat) try(ctx context.Context, w *writer) ([]call, error) {
	parameters := map[string]any{
		"model": g.model, "messages": g.messages, "stream": true, "temperature": 0.3,
		"max_completion_tokens": 1024, // reasoning included
	}
	if g.tools != nil {
		parameters["tools"] = g.tools
	}
	// Someone is waiting: as little reasoning as each family allows, and none of it
	// in the answer. A parameter that a model does not know is refused.
	switch {
	case strings.HasPrefix(g.model, "openai/gpt-oss-"):
		parameters["reasoning_effort"], parameters["include_reasoning"] = "low", false
	case strings.HasPrefix(g.model, "qwen/"):
		parameters["reasoning_effort"], parameters["reasoning_format"] = "none", "hidden"
	}
	body, err := json.Marshal(parameters)
	if err != nil {
		return nil, &Error{Failed, err}
	}
	response, err := g.request(ctx, http.MethodPost, "/chat/completions", body)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, g.refusal(response)
	}

	var made []groqCall
	reason := ""
	lines := bufio.NewScanner(io.LimitReader(response.Body, maxStream))
	lines.Buffer(nil, maxBody)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if !ok {
			continue
		}
		if strings.TrimSpace(data) == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string     `json:"content"`
					Calls   []groqCall `json:"tool_calls"`
				} `json:"delta"`
				Reason string `json:"finish_reason"`
			} `json:"choices"`
			Error *groqError `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil, &Error{Failed, fmt.Errorf("unexpected event: %w", err)}
		}
		if chunk.Error != nil {
			return nil, g.failure(0, *chunk.Error, false)
		}
		for _, choice := range chunk.Choices {
			for _, part := range choice.Delta.Calls {
				made = join(made, part)
			}
			if !w.add(choice.Delta.Content) {
				return nil, nil
			}
			if choice.Reason != "" {
				reason = choice.Reason
			}
		}
	}
	if err := lines.Err(); err != nil {
		return nil, &Error{Failed, g.scrub("interrupted answer: " + err.Error())}
	}
	switch {
	case reason == "":
		return nil, &Error{Failed, errors.New("interrupted answer")}
	case reason == "length": // a call may be cut as well
		w.cut(w.text)
		return nil, nil
	case len(made) == 0:
		return nil, nil
	}
	return g.calls(made)
}

// join adds a part of a call to the one it continues, or starts another.
func join(made []groqCall, part groqCall) []groqCall {
	i := slices.IndexFunc(made, func(c groqCall) bool { return c.Index == part.Index })
	if i < 0 {
		return append(made, part)
	}
	if made[i].ID == "" {
		made[i].ID = part.ID
	}
	made[i].Function.Name += part.Function.Name
	made[i].Function.Arguments += part.Function.Arguments
	return made
}

// calls keeps the reply for the next request, and returns the calls in it.
func (g *groqChat) calls(made []groqCall) ([]call, error) {
	calls, reply := make([]call, len(made)), make([]any, len(made))
	for i, m := range made {
		arguments := m.Function.Arguments
		if strings.TrimSpace(arguments) == "" {
			arguments = "{}"
		}
		if !json.Valid([]byte(arguments)) {
			return nil, errBadCall
		}
		calls[i] = call{m.ID, m.Function.Name, json.RawMessage(arguments)}
		reply[i] = map[string]any{
			"id": m.ID, "type": "function", "function": map[string]string{"name": m.Function.Name, "arguments": arguments},
		}
	}
	g.messages = append(g.messages, map[string]any{"role": "assistant", "content": "", "tool_calls": reply})
	return calls, nil
}
