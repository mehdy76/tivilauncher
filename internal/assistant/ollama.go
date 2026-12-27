package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The defaults of the local engine.
const (
	DefaultOllamaAddress = "http://127.0.0.1:11434"
	DefaultOllamaModel   = "qwen3.5:4b"
	// formerModel was the default one: PCs that only have it keep it.
	formerModel = "ministral-3:3b"
)

var hostName = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_-]{0,62})(\.[A-Za-z0-9_-]{1,63})*\.?$`)

// Ollama answers with a model of an Ollama server, usually the one of this PC.
type Ollama struct {
	base      string
	model     string
	http      *http.Client
	limits    limits
	installed func() bool
	former    string         // to use when model is not there, or empty
	extra     map[string]any // options to try, for TestLive
}

// NewOllama refuses an address or a model name that is not one. Empty ones
// mean the defaults.
func NewOllama(address, model string) (*Ollama, error) {
	base, err := parseAddress(address)
	if err != nil {
		return nil, err
	}
	former := ""
	if model == "" {
		model, former = DefaultOllamaModel, formerModel
	}
	if !modelName.MatchString(model) {
		return nil, errors.New("invalid model name")
	}
	return &Ollama{
		base: base, model: model, former: former, http: newHTTPClient(), installed: ollamaInstalled,
		// A model is first read from the disk, which is slow without a GPU.
		limits: limits{first: 2 * time.Minute, idle: 30 * time.Second, total: 4 * time.Minute},
	}, nil
}

// parseAddress gives the base of an Ollama server: http(s), a host and maybe a
// port, nothing else.
func parseAddress(address string) (string, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return DefaultOllamaAddress, nil
	}
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	invalid := errors.New("invalid Ollama address: expected http://host:port")
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Opaque != "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", invalid
	}
	host := u.Hostname()
	if _, err := netip.ParseAddr(host); err != nil && (len(host) > 253 || !hostName.MatchString(host)) {
		return "", invalid
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", invalid
		}
	}
	return u.Scheme + "://" + u.Host, nil
}

// ollamaPath finds the program of Ollama.
func ollamaPath() (string, error) {
	if path, err := exec.LookPath("ollama"); err == nil {
		return path, nil
	}
	// Its installer adds it to the PATH, which running programs do not see.
	path := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Ollama", "ollama.exe")
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	return path, nil
}

func ollamaInstalled() bool {
	_, err := ollamaPath()
	return err == nil
}

// startOllama runs the server of this PC without a window, and leaves it
// running: its models unload by themselves. host is where it must listen, ""
// for where Ollama listens by itself.
func startOllama(host string) error {
	path, err := ollamaPath()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, "serve")
	if host != "" {
		cmd.Env = append(os.Environ(), "OLLAMA_HOST="+host)
	}
	hide(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// unreachable says why the server did not answer.
func (o *Ollama) unreachable() Code {
	u, err := url.Parse(o.base)
	if err != nil {
		return Offline
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return Offline // another machine
	}
	if o.installed() {
		return NotRunning
	}
	return NotInstalled
}

// Models lists the models that are downloaded and can answer.
func (o *Ollama) Models(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, o.base+"/api/tags", nil)
	if err != nil {
		return nil, &Error{Failed, err}
	}
	response, err := o.http.Do(request)
	if err != nil {
		return nil, &Error{o.unreachable(), err}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, &Error{Failed, fmt.Errorf("status %d from Ollama", response.StatusCode)}
	}
	var list struct {
		Models []struct {
			Name         string   `json:"name"`
			Capabilities []string `json:"capabilities"` // unknown to older versions
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(&list); err != nil {
		return nil, &Error{Failed, err}
	}
	names := make([]string, 0, len(list.Models))
	for _, m := range list.Models {
		if modelName.MatchString(m.Name) && (len(m.Capabilities) == 0 || slices.Contains(m.Capabilities, "completion")) {
			names = append(names, m.Name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// Status implements Engine.
func (o *Ollama) Status(ctx context.Context) Code {
	names, err := o.Models(ctx)
	if err != nil {
		return CodeOf(err)
	}
	// A name without a tag means the one tagged "latest".
	full := func(name string) string {
		if !strings.Contains(name[strings.LastIndex(name, "/")+1:], ":") {
			name += ":latest"
		}
		return strings.ToLower(name)
	}
	there := func(model string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return full(n) == full(model) })
	}
	if there(o.model) || o.former != "" && there(o.former) {
		return Ready
	}
	return ModelMissing
}

// answering is the model that answers, once a question was asked.
func (o *Ollama) answering() string { return o.model }

// Ask implements Engine.
func (o *Ollama) Ask(ctx context.Context, q Question, onText func(string)) (Answer, error) {
	return ask(ctx, q, onText, o.limits, func(ctx context.Context, w *writer) error {
		c := o.chat(q)
		err := converse(ctx, c, q.Tools, w)
		if errors.Is(err, errNoTools) { // an older model: it can still talk
			q.Tools = nil
			system, _ := conversation(q)
			c.messages[0], c.tools = message{"system", system}, nil
			err = converse(ctx, c, nil, w)
		}
		return err
	})
}

func (o *Ollama) chat(q Question) *ollamaChat {
	system, messages := conversation(q)
	c := &ollamaChat{Ollama: o, messages: []any{message{"system", system}}, words: maxWords}
	for _, m := range messages {
		c.messages = append(c.messages, m)
	}
	if q.Tools != nil {
		for _, tool := range q.Tools.Tools() {
			c.tools = append(c.tools, map[string]any{"type": "function", "function": map[string]any{
				"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters,
			}})
		}
	}
	return c
}

// prime asks for a single token: Ollama then keeps the model, and what it has read of
// the instructions, which are the same for the question to come.
func (o *Ollama) prime(ctx context.Context, q Question) error {
	c := o.chat(q)
	c.words = 1
	_, err := c.next(ctx, &writer{alive: func() {}, wait: func() {}})
	return err
}

const maxWords = 500 // tokens of an answer

var errNoTools = errors.New("the model cannot call tools")

type ollamaChat struct {
	*Ollama
	messages []any
	tools    []any
	words    int // tokens at most
}

type ollamaCall struct {
	ID       string `json:"id,omitempty"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

func (o *ollamaChat) give(calls []call, results []Result) {
	for i, result := range results {
		o.messages = append(o.messages, map[string]string{
			"role": "tool", "tool_name": calls[i].name, "tool_call_id": calls[i].id, "content": result.Text,
		})
	}
}

func (o *ollamaChat) next(ctx context.Context, w *writer) ([]call, error) {
	options := map[string]any{"temperature": 0.3, "num_ctx": 4096, "num_predict": o.words}
	parameters := map[string]any{
		"model": o.model, "messages": o.messages,
		"stream": true, "think": false, "keep_alive": "10m", "options": options,
	}
	maps.Copy(options, o.extra)
	if o.tools != nil {
		parameters["tools"] = o.tools
		options["num_ctx"] = 8192 // for what the searches find
	}
	body, err := json.Marshal(parameters)
	if err != nil {
		return nil, &Error{Failed, err}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, o.base+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, &Error{Failed, err}
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := o.http.Do(request)
	if err != nil {
		return nil, &Error{o.unreachable(), err}
	}
	defer response.Body.Close()

	decoder := json.NewDecoder(io.LimitReader(response.Body, maxStream))
	if response.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		_ = decoder.Decode(&failure)
		if o.tools != nil && response.StatusCode == http.StatusBadRequest && strings.Contains(failure.Error, "does not support tools") {
			return nil, errNoTools
		}
		code := Failed
		if response.StatusCode == http.StatusNotFound && strings.Contains(failure.Error, "not found") {
			if o.former != "" {
				o.model, o.former = o.former, ""
				return o.next(ctx, w)
			}
			code = ModelMissing
		}
		return nil, &Error{code, fmt.Errorf("status %d from Ollama: %s", response.StatusCode, clip(failure.Error, maxFact))}
	}
	var said strings.Builder
	var made []ollamaCall
	for {
		var chunk struct {
			Message struct {
				Content  string       `json:"content"`
				Thinking string       `json:"thinking"`
				Calls    []ollamaCall `json:"tool_calls"`
			} `json:"message"`
			Done       bool   `json:"done"`
			DoneReason string `json:"done_reason"`
			Error      string `json:"error"`
		}
		if err := decoder.Decode(&chunk); err != nil {
			return nil, &Error{Failed, fmt.Errorf("interrupted answer: %w", err)}
		}
		if chunk.Error != "" {
			return nil, &Error{Failed, errors.New(clip(chunk.Error, maxFact))}
		}
		said.WriteString(chunk.Message.Content)
		made = append(made, chunk.Message.Calls...)
		if !w.add(chunk.Message.Content) {
			return nil, nil
		}
		if chunk.Done {
			if chunk.DoneReason == "length" {
				w.cut(w.text)
				return nil, nil
			}
			break
		}
	}
	if len(made) == 0 && o.tools != nil {
		made = writtenCall(said.String())
	}
	if len(made) == 0 {
		return nil, nil
	}
	o.messages = append(o.messages, map[string]any{"role": "assistant", "content": said.String(), "tool_calls": made})
	calls := make([]call, len(made))
	for i, m := range made {
		calls[i] = call{m.ID, m.Function.Name, m.Function.Arguments}
	}
	return calls, nil
}

var (
	written  = regexp.MustCompile(`^\s*` + "`*" + `(search|my_list|play|choose|open_app|news|weather|browse)\((.*)\)` + "`*" + `\s*$`)
	argument = regexp.MustCompile(`(\w+)\s*[=:]\s*("(?:[^"\\]|\\.)*"|\[[\d,\s]*\]|\d+|true|false)`)
)

// writtenCall reads a call that a small model wrote as its answer rather than made:
// search(text="Dune", source="all"). It must be the whole answer.
func writtenCall(said string) []ollamaCall {
	parts := written.FindStringSubmatch(said)
	if parts == nil {
		return nil
	}
	arguments := map[string]json.RawMessage{}
	for _, a := range argument.FindAllStringSubmatch(parts[2], -1) {
		if json.Valid([]byte(a[2])) {
			arguments[a[1]] = json.RawMessage(a[2])
		}
	}
	var c ollamaCall
	c.Function.Name = parts[1]
	c.Function.Arguments, _ = json.Marshal(arguments)
	return []ollamaCall{c}
}
