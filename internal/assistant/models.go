package assistant

import (
	"context"
	"errors"
	"strings"
)

// Advised is a model that the settings propose.
type Advised struct {
	ID string  `json:"id"`
	GB float64 `json:"gb"` // to download, 0 for those over the Internet
}

// GroqModels start with the default one. The last one is a preview, which Groq may
// remove at short notice.
var GroqModels = []Advised{{ID: DefaultGroqModel}, {ID: "openai/gpt-oss-20b"}, {ID: "qwen/qwen3.8-27b"}}

// OllamaModels are those that were tried with TestLive, the best one first.
var OllamaModels = []Advised{{"qwen3.5:4b", 3.3}, {DefaultOllamaModel, 3}}

// ClaudeModels go from the cheapest to the dearest.
var ClaudeModels = []Advised{{ID: DefaultClaudeModel}, {ID: "claude-sonnet-5-6"}, {ID: "claude-opus-5-6"}}

// Downloaded lists the models of an Ollama server. That of this PC is started if
// it is installed but does not run.
func Downloaded(ctx context.Context, address string) ([]string, error) {
	o, err := NewOllama(address, "")
	if err != nil {
		return nil, err
	}
	if err := o.ready(ctx); err != nil {
		return nil, err
	}
	return o.Models(ctx)
}

// Pull downloads a model into an Ollama server; see Downloaded and PullDefault.
func Pull(ctx context.Context, address, model string, progress func(done, total int64)) error {
	o, err := NewOllama(address, model)
	if err != nil {
		return err
	}
	if err := o.ready(ctx); err != nil {
		return err
	}
	return o.pull(ctx, progress)
}

func (o *Ollama) ready(ctx context.Context) error {
	_, err := o.Models(ctx)
	if err == nil || CodeOf(err) != NotRunning {
		return err
	}
	if o.waitServer(ctx, 0, startWait, func(string) error { return startOllama(listen(o.base)) }) != nil {
		return &Error{NotRunning, errors.New("the server does not start")}
	}
	return nil
}

// listen gives what startOllama takes for a server to answer at base.
func listen(base string) string {
	if base == DefaultOllamaAddress {
		return ""
	}
	_, host, _ := strings.Cut(base, "://")
	return host
}
