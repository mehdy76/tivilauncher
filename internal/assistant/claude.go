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
	"net/url"
	"slices"
	"strings"
	"time"
)

// DefaultClaudeModel is the small and cheap one.
const DefaultClaudeModel = "claude-haiku-5-5"

const (
	claudeAddress = "https://api.anthropic.com"
	claudeVersion = "2026-10-21"
)

// Claude answers with the Claude API, on the key of the user.
type Claude struct {
	key    func() string // a function, so that printing a Claude shows no key
	model  string
	base   string
	http   *http.Client
	limits limits
}

// NewClaude takes the key of the user, which may be empty: the status then says
// so. An empty or invalid model means the default one.
func NewClaude(key, model string) *Claude {
	key = strings.TrimSpace(key)
	if !modelName.MatchString(model) {
		model = DefaultClaudeModel
	}
	return &Claude{
		key: func() string { return key }, model: model, base: claudeAddress, http: newHTTPClient(),
		limits: limits{first: 30 * time.Second, idle: 30 * time.Second, total: 90 * time.Second},
	}
}

func (c *Claude) request(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, &Error{Failed, err}
	}
	request.Header.Set("X-Api-Key", c.key())
	request.Header.Set("Anthropic-Version", claudeVersion)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, &Error{Offline, c.scrub(err.Error())}
	}
	return response, nil
}

// scrub removes the key from a text that goes to the log, should a server or a
// proxy repeat it.
func (c *Claude) scrub(text string) error {
	if key := c.key(); key != "" {
		text = strings.ReplaceAll(text, key, "(key)")
	}
	return errors.New(clip(text, 2*maxFact))
}

type apiError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Details struct {
		Code string `json:"error_code"`
	} `json:"details"`
}

// failure classifies an error of the API. status is 0 for one in a stream.
func (c *Claude) failure(status int, e apiError) *Error {
	code := Failed
	text := strings.ToLower(e.Message)
	switch {
	case e.Details.Code == "enforced_spend_limit_reached" || e.Type == "billing_error" || status == http.StatusPaymentRequired,
		// The API has no code of its own for these.
		status == http.StatusBadRequest && (strings.Contains(text, "credit balance") || strings.Contains(text, "usage limit")):
		code = Quota
	case e.Type == "authentication_error" || e.Type == "permission_error" ||
		status == http.StatusUnauthorized || status == http.StatusForbidden:
		code = KeyRefused
	case e.Type == "not_found_error" || status == http.StatusNotFound:
		code = ModelMissing
	case e.Type == "rate_limit_error" || e.Type == "overloaded_error" ||
		status == http.StatusTooManyRequests || status == 529:
		code = RateLimited
	}
	return &Error{code, c.scrub(fmt.Sprintf("Claude API %d %s: %s", status, e.Type, e.Message))}
}

func (c *Claude) refusal(response *http.Response) *Error {
	var body struct {
		Error apiError `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(&body)
	return c.failure(response.StatusCode, body.Error)
}

// Status implements Engine. It asks about the model, which costs nothing, so it
// cannot tell that the credit is exhausted: Ask does.
func (c *Claude) Status(ctx context.Context) Code {
	if c.key() == "" {
		return KeyMissing
	}
	ctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	response, err := c.request(ctx, http.MethodGet, "/v1/models/"+url.PathEscape(c.model), nil)
	if err != nil {
		return CodeOf(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return c.refusal(response).Code
	}
	return Ready
}

// Ask implements Engine.
func (c *Claude) Ask(ctx context.Context, q Question, onText func(string)) (Answer, error) {
	if c.key() == "" {
		return Answer{}, &Error{Code: KeyMissing}
	}
	return ask(ctx, q, onText, c.limits, func(ctx context.Context, w *writer) error {
		system, messages := conversation(q)
		chat := &claudeChat{Claude: c, system: system}
		for _, m := range messages {
			chat.messages = append(chat.messages, m)
		}
		if q.Tools != nil {
			for _, tool := range q.Tools.Tools() {
				chat.tools = append(chat.tools, map[string]any{
					"name": tool.Name, "description": tool.Description, "input_schema": tool.Parameters,
				})
			}
		}
		return converse(ctx, chat, q.Tools, w)
	})
}

type claudeChat struct {
	*Claude
	system   string
	messages []any
	tools    []any
}

func (c *claudeChat) give(calls []call, results []Result) {
	blocks := make([]any, len(results))
	for i, result := range results {
		blocks[i] = map[string]any{
			"type": "tool_result", "tool_use_id": calls[i].id, "content": result.Text, "is_error": result.Failed,
		}
	}
	c.messages = append(c.messages, map[string]any{"role": "user", "content": blocks})
}

// block is a part of a reply. It goes back as it came, reasoning included: the API
// refuses a reply that was changed.
type block struct {
	fields                           map[string]any
	text, thinking, signature, input strings.Builder
}

func (b *block) whole() (map[string]any, error) {
	for name, more := range map[string]*strings.Builder{"text": &b.text, "thinking": &b.thinking, "signature": &b.signature} {
		if more.Len() > 0 {
			start, _ := b.fields[name].(string)
			b.fields[name] = start + more.String()
		}
	}
	if b.input.Len() > 0 {
		if !json.Valid([]byte(b.input.String())) {
			return nil, &Error{Failed, errors.New("unreadable arguments of a call")}
		}
		b.fields["input"] = json.RawMessage(b.input.String())
	}
	return b.fields, nil
}

func (c *claudeChat) next(ctx context.Context, w *writer) ([]call, error) {
	parameters := map[string]any{
		"model": c.model, "system": c.system, "messages": c.messages, "stream": true, "max_tokens": 4096,
	}
	if c.tools != nil {
		parameters["tools"] = c.tools
	}
	// A Haiku answers sooner and cheaper without thinking. Larger models
	// refuse to have it turned off.
	if strings.HasPrefix(c.model, "claude-haiku-") {
		parameters["thinking"] = map[string]string{"type": "disabled"}
		parameters["max_tokens"] = 1024
	} else if slices.ContainsFunc(ClaudeModels, func(m Advised) bool { return m.ID == c.model }) {
		parameters["output_config"] = map[string]string{"effort": "low"} // someone is waiting
	}
	body, err := json.Marshal(parameters)
	if err != nil {
		return nil, &Error{Failed, err}
	}
	response, err := c.request(ctx, http.MethodPost, "/v1/messages", body)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, c.refusal(response)
	}

	var blocks []*block
	reason := ""
	// Server-sent events. Every "data" line is a whole JSON object that names
	// its type, so the "event" lines add nothing.
	lines := bufio.NewScanner(io.LimitReader(response.Body, maxStream))
	lines.Buffer(nil, maxBody)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if !ok {
			continue
		}
		var event struct {
			Type  string         `json:"type"`
			Block map[string]any `json:"content_block"`
			Delta struct {
				Type       string `json:"type"`
				Text       string `json:"text"`
				Thinking   string `json:"thinking"`
				Signature  string `json:"signature"`
				Input      string `json:"partial_json"`
				StopReason string `json:"stop_reason"`
			} `json:"delta"`
			Error apiError `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return nil, &Error{Failed, fmt.Errorf("unexpected event: %w", err)}
		}
		switch event.Type {
		case "content_block_start":
			blocks = append(blocks, &block{fields: event.Block})
		case "content_block_delta":
			if n := len(blocks); n > 0 { // blocks come one after the other
				last := blocks[n-1]
				last.text.WriteString(event.Delta.Text)
				last.thinking.WriteString(event.Delta.Thinking)
				last.signature.WriteString(event.Delta.Signature)
				last.input.WriteString(event.Delta.Input)
			}
			token := ""
			if event.Delta.Type == "text_delta" {
				token = event.Delta.Text
			}
			if !w.add(token) {
				return nil, nil
			}
		case "message_delta":
			reason = event.Delta.StopReason
			switch reason {
			case "refusal":
				w.show("") // what came before a refusal must not be kept
				return nil, &Error{Code: Refused}
			case "max_tokens":
				w.cut(w.text)
			}
		case "message_stop":
			if reason != "tool_use" {
				return nil, nil
			}
			return c.calls(blocks)
		case "error":
			return nil, c.failure(0, event.Error)
		}
	}
	if err := lines.Err(); err != nil {
		return nil, &Error{Failed, c.scrub("interrupted answer: " + err.Error())}
	}
	return nil, &Error{Failed, errors.New("interrupted answer")}
}

// calls keeps the reply for the next request, and returns the calls in it.
func (c *claudeChat) calls(blocks []*block) (calls []call, err error) {
	var reply []any
	for _, b := range blocks {
		fields, err := b.whole()
		if err != nil {
			return nil, err
		}
		if fields["type"] == "text" && fields["text"] == "" {
			continue // the API gives some but takes none
		}
		reply = append(reply, fields)
		if fields["type"] != "tool_use" {
			continue
		}
		id, _ := fields["id"].(string)
		name, _ := fields["name"].(string)
		input, err := json.Marshal(fields["input"])
		if err != nil {
			return nil, &Error{Failed, err}
		}
		calls = append(calls, call{id, name, input})
	}
	c.messages = append(c.messages, map[string]any{"role": "assistant", "content": reply})
	return calls, nil
}
