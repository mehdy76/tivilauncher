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
		return c.stream(ctx, q, w)
	})
}

func (c *Claude) stream(ctx context.Context, q Question, w *writer) error {
	system, messages := conversation(q)
	parameters := map[string]any{
		"model": c.model, "system": system, "messages": messages, "stream": true, "max_tokens": 4096,
	}
	// A Haiku answers sooner and cheaper without thinking. Larger models
	// refuse to have it turned off.
	if strings.HasPrefix(c.model, "claude-haiku-") {
		parameters["thinking"] = map[string]string{"type": "disabled"}
		parameters["max_tokens"] = 1024
	}
	body, err := json.Marshal(parameters)
	if err != nil {
		return &Error{Failed, err}
	}
	response, err := c.request(ctx, http.MethodPost, "/v1/messages", body)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return c.refusal(response)
	}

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
			Type  string `json:"type"`
			Delta struct {
				Type       string `json:"type"`
				Text       string `json:"text"`
				StopReason string `json:"stop_reason"`
			} `json:"delta"`
			Error apiError `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return &Error{Failed, fmt.Errorf("unexpected event: %w", err)}
		}
		switch event.Type {
		case "content_block_delta":
			token := ""
			if event.Delta.Type == "text_delta" {
				token = event.Delta.Text
			}
			if !w.add(token) {
				return nil
			}
		case "message_delta":
			switch event.Delta.StopReason {
			case "refusal":
				w.show("") // what came before a refusal must not be kept
				return &Error{Code: Refused}
			case "max_tokens":
				w.cut(w.text)
			}
		case "message_stop":
			return nil
		case "error":
			return c.failure(0, event.Error)
		}
	}
	if err := lines.Err(); err != nil {
		return &Error{Failed, c.scrub("interrupted answer: " + err.Error())}
	}
	return &Error{Failed, errors.New("interrupted answer")}
}
