package assistant

import (
	"context"
	"time"
)

const (
	warmTime = 2 * time.Minute // on a small PC, for a model to be read
	// Shorter than how long Ollama keeps a model.
	warmFor = 8 * time.Minute
)

// primer is an engine that is faster once it has read its instructions.
type primer interface {
	prime(ctx context.Context, q Question) error
}

// Warm makes the engine read the model and its instructions in the background, for
// the first words of the next answer to come sooner. Claude costs money and Groq
// counts the requests: nothing is asked to them.
func (s *Session) Warm(ctx context.Context, language string) {
	settings := s.settings()
	if settings.remote() {
		return
	}
	s.mu.Lock()
	if s.busy || s.warmed == settings && time.Since(s.warmedAt) < warmFor {
		s.mu.Unlock()
		return
	}
	s.warmed, s.warmedAt = settings, time.Now()
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(ctx, warmTime)
		defer cancel()
		engine, err := s.engine(settings, "")
		if err != nil {
			return // the question will tell
		}
		p, ok := engine.(primer)
		if !ok {
			return
		}
		s.wake(ctx, engine, settings.Address)
		q := Question{Text: "Bonjour", Language: language}
		if s.Tools != nil {
			q.Tools = s.Tools(q.Text, language)
		}
		if err := p.prime(ctx, q); err != nil {
			s.log.Info("assistant: not ready in advance", "code", CodeOf(err))
		}
	}()
}
