package main

import (
	"context"
	"path/filepath"

	"tivilauncher/internal/assistant"
	"tivilauncher/internal/secret"
)

// claudeKeyFile holds the key of the user, encrypted. The configuration window
// writes it.
const claudeKeyFile = "claude.key"

func (l *Launcher) newAssistant(data string) {
	file := secret.File(filepath.Join(data, claudeKeyFile))
	settings := func() assistant.Settings {
		l.mu.Lock()
		defer l.mu.Unlock()
		c := l.cfg.Assistant
		return assistant.Settings{Engine: c.Engine, Address: c.Address, Model: c.Model, ClaudeModel: c.ClaudeModel}
	}
	key := func() string {
		key, err := file.Load()
		if err != nil {
			l.log.Error("cannot read the key of Claude", "error", err)
		}
		return string(key)
	}
	l.assistant = assistant.NewSession(settings, key, l.log.With("source", "assistant"), func() { l.publish() })
	l.assistant.Tools = l.assistantTools
}

// Ask gives a question to the assistant, along with what the page knows. The
// answer comes with the snapshots.
func (l *Launcher) Ask(text string, facts assistant.Facts) error {
	l.mu.Lock()
	language := l.cfg.UI.Language
	l.mu.Unlock()
	return l.assistant.Ask(context.Background(), text, language, facts)
}

// StopAnswer keeps what was already said.
func (l *Launcher) StopAnswer() { l.assistant.Stop() }
