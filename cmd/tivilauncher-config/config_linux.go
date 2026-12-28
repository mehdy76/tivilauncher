package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"tivilauncher/internal/extras"
	"tivilauncher/internal/logfile"
	"tivilauncher/internal/speech"
	"tivilauncher/internal/voice"
)

// compose writes arguments on one line, the way a terminal reads them.
func compose(args []string) string {
	words := make([]string, len(args))
	for i, arg := range args {
		words[i] = arg
		if arg == "" || strings.ContainsAny(arg, " \t\n'\"\\$`&|;<>()*?[]#~!{}") {
			words[i] = "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
		}
	}
	return strings.Join(words, " ")
}

// split is the opposite. It knows quotes and backslashes, and nothing else of a shell:
// a $ or a * is itself.
func split(line string) ([]string, error) {
	var words []string
	var word strings.Builder
	started, quote, escaped := false, rune(0), false
	for _, c := range line {
		switch {
		case escaped:
			// Between double quotes, a backslash only changes some characters.
			if quote == '"' && !strings.ContainsRune("\"\\$`", c) {
				word.WriteByte('\\')
			}
			word.WriteRune(c)
			escaped = false
		case c == '\\' && quote != '\'':
			escaped, started = true, true
		case quote != 0 && c == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(c)
		case c == '\'' || c == '"':
			quote, started = c, true
		case c == ' ' || c == '\t' || c == '\n':
			if started {
				words = append(words, word.String())
			}
			word.Reset()
			started = false
		default:
			word.WriteRune(c)
			started = true
		}
	}
	if quote != 0 || escaped {
		return nil, errors.New("a quote is not closed")
	}
	if started {
		words = append(words, word.String())
	}
	return words, nil
}

// noBrowser looks for those of internal/webview.
func noBrowser() bool {
	for _, name := range []string{"google-chrome-stable", "google-chrome", "chromium", "/snap/bin/chromium"} {
		if _, err := exec.LookPath(name); err == nil {
			return false
		}
	}
	return true
}

// The parts of the voice, and the sizes of what internal/extras downloads for them.
const (
	partListen = "listen"
	partSpeak  = "speak"

	listenMB   = 275
	accurateMB = 574 // more, on a PC that is powerful enough
	speakMB    = 97
)

// Where the launcher looks for them.
func (c *Config) voiceDir() string  { return filepath.Join(c.data, "whisper") }
func (c *Config) speechDir() string { return filepath.Join(c.data, speech.Folder) }

func (c *Config) parts() []Part {
	missing := []Part{}
	if !voice.Installed(c.voiceDir()) {
		size := listenMB
		if voice.Powerful() {
			size += accurateMB
		}
		missing = append(missing, Part{partListen, size})
	}
	if !speech.Installed(c.speechDir()) {
		missing = append(missing, Part{partSpeak, speakMB})
	}
	return missing
}

// InstallPart downloads a part for this account, and tells whether it is there now.
func (c *Config) InstallPart(ctx context.Context, name string) bool {
	var err error
	switch name {
	case partListen:
		err = extras.InstallVoice(ctx, c.voiceDir())
	case partSpeak:
		err = extras.InstallSpeech(ctx, c.speechDir())
	default:
		err = errors.New("unknown part")
	}
	if err != nil {
		c.logFailure(name, err)
		return false
	}
	// The launcher only looks for them when it starts, which it does again once its
	// settings have changed. Without a file, it will at the next session.
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = os.Chtimes(c.path, time.Time{}, time.Now())
	return true
}

func (c *Config) logFailure(name string, failure error) {
	file, err := logfile.Open(filepath.Join(c.data, "logs", "config.log"), 1<<18, 1)
	if err != nil {
		return
	}
	defer file.Close()
	slog.New(slog.NewJSONHandler(file, nil)).Error("not installed", "name", name, "error", failure)
}

// PickProgram returns the path of a program, or "" if none was chosen.
func (c *Config) PickProgram(title string) string {
	path, err := application.Get().Dialog.OpenFile().SetTitle(title).SetDirectory("/usr/bin").
		AttachToWindow(c.window).PromptForSingleSelection()
	if err != nil {
		return ""
	}
	return path
}
