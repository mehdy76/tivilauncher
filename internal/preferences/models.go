package preferences

import (
	"context"
	"strings"
	"sync/atomic"

	"tivilauncher/internal/assistant"
)

// Models are those that the assistant may use.
type Models struct {
	Ollama []assistant.Advised `json:"ollama"`
	Claude []assistant.Advised `json:"claude"`
	Groq   []assistant.Advised `json:"groq"`
	// Downloaded are the models of Ollama, null when Code tells why it did not say.
	Downloaded []string       `json:"downloaded"`
	Code       assistant.Code `json:"code"`
}

// ListModels asks the Ollama of an address for its own, and starts it if needed.
func ListModels(ctx context.Context, address string) Models {
	m := Models{Ollama: assistant.OllamaModels, Claude: assistant.ClaudeModels, Groq: assistant.GroqModels}
	var err error
	if m.Downloaded, err = assistant.Downloaded(ctx, address); err != nil {
		m.Code = assistant.CodeOf(err)
	}
	return m
}

// Download gets a model of Ollama. Its zero value is ready to use.
type Download struct{ percent atomic.Int64 }

// Run tells whether it could. Ollama resumes a download that was interrupted.
func (d *Download) Run(ctx context.Context, address, model string) bool {
	d.percent.Store(0)
	defer d.percent.Store(0)
	return assistant.Pull(ctx, address, strings.TrimSpace(model), func(done, total int64) {
		d.percent.Store(done * 100 / max(total, 1))
	}) == nil
}

// Progress is a percentage, 0 when unknown.
func (d *Download) Progress() int64 { return d.percent.Load() }
