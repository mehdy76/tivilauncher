package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	ownStart   = 15 * time.Second // for a new Ollama to start its server by itself
	startLimit = time.Minute
	pullIdle   = 5 * time.Minute // checking what was downloaded says nothing
)

// Installed tells whether Ollama and the default model are on this PC.
func Installed(ctx context.Context) (ollama, model bool) {
	if !ollamaInstalled() {
		return false, false
	}
	// The file first, because the server may not be running.
	dir := os.Getenv("OLLAMA_MODELS")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".ollama", "models")
	}
	name, tag, _ := strings.Cut(DefaultOllamaModel, ":")
	if _, err := os.Stat(filepath.Join(dir, "manifests", "registry.ollama.ai", "library", name, tag)); err == nil {
		return true, true
	}
	o, err := NewOllama("", "")
	return true, err == nil && o.Status(ctx) == Ready
}

// PullDefault downloads the default model into the Ollama of this PC, which it
// starts if needed. progress receives what is done and the total, in bytes.
func PullDefault(ctx context.Context, progress func(done, total int64)) error {
	o, err := NewOllama("", "")
	if err != nil {
		return err
	}
	if err := o.waitServer(ctx, ownStart, startLimit, startOllama); err != nil {
		return err
	}
	return o.pull(ctx, progress)
}

// waitServer starts the server if it does not answer after patience.
func (o *Ollama) waitServer(ctx context.Context, patience, limit time.Duration, start func(string) error) error {
	begun, started := time.Now(), false
	for {
		_, err := o.Models(ctx)
		if err == nil {
			return nil
		}
		if waited := time.Since(begun); waited > limit {
			return fmt.Errorf("the server of Ollama does not answer: %w", err)
		} else if waited > patience && !started {
			started = true
			if err := start(""); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(startProbe):
		}
	}
}

// pull downloads the model. Ollama checks it, and resumes what was interrupted.
func (o *Ollama) pull(ctx context.Context, progress func(done, total int64)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stalled := time.AfterFunc(pullIdle, cancel)
	defer stalled.Stop()
	body, err := json.Marshal(map[string]any{"model": o.model, "stream": true})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, o.base+"/api/pull", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := o.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	decoder := json.NewDecoder(response.Body) // unlimited: a line for each step, for hours maybe
	var largest int64
	for {
		var step struct {
			Status    string `json:"status"`
			Total     int64  `json:"total"`
			Completed int64  `json:"completed"`
			Error     string `json:"error"`
		}
		if err := decoder.Decode(&step); err != nil {
			return fmt.Errorf("interrupted download, status %d: %w", response.StatusCode, err)
		}
		stalled.Reset(pullIdle)
		if step.Error != "" {
			return errors.New(clip(step.Error, maxFact))
		}
		if response.StatusCode != http.StatusOK {
			return fmt.Errorf("status %d from Ollama", response.StatusCode)
		}
		// One file is nearly the whole model: the others would only make it jump.
		if step.Total > 0 && step.Total >= largest {
			largest = step.Total
			progress(step.Completed, step.Total)
		}
		if step.Status == "success" {
			return nil
		}
	}
}
