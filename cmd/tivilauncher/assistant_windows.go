package main

import (
	"context"
	"os"
	"path/filepath"

	"tivilauncher/internal/assistant"
	"tivilauncher/internal/secret"
	"tivilauncher/internal/speech"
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
	l.speechDir = filepath.Join(data, speech.Folder)
	l.voices = speech.Available(l.speechDir)
	l.assistant.Aloud = func(language string) assistant.Voice {
		// The typed nil of a missing reader would not be nil for the session.
		if r := l.newReader(language); r != nil {
			return r
		}
		return nil
	}
}

// newReader starts the voice that the user chose, or returns nil. The voices only
// speak French.
func (l *Launcher) newReader(language string) *speech.Reader {
	l.mu.Lock()
	voice := speech.Choose(l.voices, l.cfg.Assistant.Voice)
	l.mu.Unlock()
	if voice == speech.Off || language != "fr" {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		l.log.Error("cannot read the answer aloud", "error", err)
		return nil
	}
	r := speech.Start(l.log.With("source", "speech"), exe, "--speak", voice, "--voices", l.speechDir)
	l.speaking(r.Done())
	return r
}

// tryVoice lets the user hear the voice just chosen.
func (l *Launcher) tryVoice() {
	l.mu.Lock()
	language := l.cfg.UI.Language
	l.mu.Unlock()
	next := l.newReader(language)
	l.mu.Lock()
	last := l.trial
	l.trial = next
	l.mu.Unlock()
	if last != nil {
		last.Stop()
	}
	if next != nil {
		next.End("Bonjour ! Voici la voix qui lira les réponses de l’assistant.")
	}
}

// hush stops every voice.
func (l *Launcher) hush() {
	l.assistant.Hush()
	l.mu.Lock()
	last := l.trial
	l.trial = nil
	l.mu.Unlock()
	if last != nil {
		last.Stop()
	}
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
