package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	DefaultOllamaModel   = "ministral-3:3b"
)

var hostName = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_-]{0,62})(\.[A-Za-z0-9_-]{1,63})*\.?$`)

// Ollama answers with a model of an Ollama server, usually the one of this PC.
type Ollama struct {
	base      string
	model     string
	http      *http.Client
	limits    limits
	installed func() bool
}

// NewOllama refuses an address or a model name that is not one. Empty ones
// mean the defaults.
func NewOllama(address, model string) (*Ollama, error) {
	base, err := parseAddress(address)
	if err != nil {
		return nil, err
	}
	if model == "" {
		model = DefaultOllamaModel
	}
	if !modelName.MatchString(model) {
		return nil, errors.New("invalid model name")
	}
	return &Ollama{
		base: base, model: model, http: newHTTPClient(), installed: ollamaInstalled,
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

// Models lists the models that are downloaded.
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
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxBody)).Decode(&list); err != nil {
		return nil, &Error{Failed, err}
	}
	names := make([]string, 0, len(list.Models))
	for _, m := range list.Models {
		if modelName.MatchString(m.Name) {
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
	if slices.ContainsFunc(names, func(n string) bool { return full(n) == full(o.model) }) {
		return Ready
	}
	return ModelMissing
}

// Ask implements Engine.
func (o *Ollama) Ask(ctx context.Context, q Question, onText func(string)) (Answer, error) {
	return ask(ctx, q, onText, o.limits, func(ctx context.Context, w *writer) error {
		return o.stream(ctx, q, w)
	})
}

func (o *Ollama) stream(ctx context.Context, q Question, w *writer) error {
	system, messages := conversation(q)
	options := map[string]any{"temperature": 0.3, "num_ctx": 4096, "num_predict": 500}
	body, err := json.Marshal(map[string]any{
		"model": o.model, "messages": append([]message{{"system", system}}, messages...),
		"stream": true, "think": false, "keep_alive": "10m", "options": options,
	})
	if err != nil {
		return &Error{Failed, err}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, o.base+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return &Error{Failed, err}
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := o.http.Do(request)
	if err != nil {
		return &Error{o.unreachable(), err}
	}
	defer response.Body.Close()

	decoder := json.NewDecoder(io.LimitReader(response.Body, maxStream))
	if response.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		_ = decoder.Decode(&failure)
		code := Failed
		if response.StatusCode == http.StatusNotFound && strings.Contains(failure.Error, "not found") {
			code = ModelMissing
		}
		return &Error{code, fmt.Errorf("status %d from Ollama: %s", response.StatusCode, clip(failure.Error, maxFact))}
	}
	for {
		var chunk struct {
			Message struct {
				Content  string `json:"content"`
				Thinking string `json:"thinking"`
			} `json:"message"`
			Done       bool   `json:"done"`
			DoneReason string `json:"done_reason"`
			Error      string `json:"error"`
		}
		if err := decoder.Decode(&chunk); err != nil {
			return &Error{Failed, fmt.Errorf("interrupted answer: %w", err)}
		}
		if chunk.Error != "" {
			return &Error{Failed, errors.New(clip(chunk.Error, maxFact))}
		}
		if !w.add(chunk.Message.Content) {
			return nil
		}
		if chunk.Done {
			if chunk.DoneReason == "length" {
				w.cut(w.text)
			}
			return nil
		}
	}
}
