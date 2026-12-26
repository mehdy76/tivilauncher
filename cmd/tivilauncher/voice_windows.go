package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"tivilauncher/internal/apps"
	"tivilauncher/internal/remotemic"
	"tivilauncher/internal/voice"
	"tivilauncher/internal/volume"
)

// volumeSteps is how much a spoken command changes the volume: about a tenth.
const volumeSteps = 5

// opening is the status until a microphone gives sound: that of the remote may
// take seconds.
const opening = "opening"

// VoiceView is what the page shows while it listens to the user.
type VoiceView struct {
	voice.State
	Available bool   `json:"available"`
	Code      string `json:"code"` // why nothing was understood, until closed
}

func (l *Launcher) newVoice(data string) {
	l.voice = voice.New(voice.Options{
		Dir: filepath.Join(data, "whisper"), Log: l.log.With("source", "voice"),
		Remote: &remotemic.Source{Log: l.log.With("source", "remotemic")},
		Changed: func(s voice.State) {
			l.mu.Lock()
			l.heard.State = s
			l.mu.Unlock()
			l.publish()
		},
	})
	l.heard.Available = l.voice.Available()
}

// VoiceButton is the microphone button. The microphone of the remote listens for as
// long as it is held. With another one, a second press ends the sentence.
func (l *Launcher) VoiceButton() {
	l.mu.Lock()
	listening := l.heard.Status != ""
	l.mu.Unlock()
	if listening {
		l.voice.Stop()
		return
	}
	l.hush()          // the microphone would hear it
	l.voice.Prepare() // before the home screen shows: the user already speaks
	if !apps.InFront() {
		from := l.leaveApp()
		l.mu.Lock()
		l.voiceFrom = from
		l.mu.Unlock()
		l.showHome()
		l.pause()
	}
	l.askVoice()
}

// listen returns what the user says, or "" after having published why not.
func (l *Launcher) listen(ctx context.Context) string {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	l.mu.Lock()
	l.stopVoice = cancel
	l.heard.Code, l.heard.Available = "", l.voice.Available()
	l.heard.Status = opening
	spoken := l.spoken
	l.spoken = nil
	language := l.cfg.UI.Language
	l.mu.Unlock()
	l.publish()
	var text string
	var err error
	if spoken == nil {
		text, err = l.voice.Listen(ctx, language)
	} else {
		text, err = l.voice.ListenTo(ctx, spoken, language)
		spoken.Finish(text, string(voice.CodeOf(err)))
	}
	l.mu.Lock()
	l.heard.State = voice.State{}
	l.mu.Unlock()
	defer l.publish()
	if err == nil {
		return text
	}
	if ctx.Err() == nil {
		l.log.Warn("nothing understood", "error", err)
		l.mu.Lock()
		l.heard.Code = string(voice.CodeOf(err))
		l.mu.Unlock()
	}
	return ""
}

// Dictate returns what the user says.
func (l *Launcher) Dictate(ctx context.Context) string { return l.listen(ctx) }

// Command listens to an order, for the page to carry it out. Its kind is empty
// when nothing was understood.
func (l *Launcher) Command(ctx context.Context) voice.Intent {
	text := l.listen(ctx)
	if text == "" {
		return voice.Intent{}
	}
	return l.understand(text)
}

func (l *Launcher) understand(text string) voice.Intent {
	var names []voice.App
	for _, app := range l.appList() {
		if !app.Hidden {
			names = append(names, voice.App{ID: app.ID, Name: app.Name})
		}
	}
	return voice.Parse(text, names)
}

// CloseVoice gives up on listening, or forgets why nothing was understood. With
// resume, the application left to listen comes back.
func (l *Launcher) CloseVoice(resume bool) {
	l.mu.Lock()
	l.stopVoice()
	from := l.voiceFrom
	l.voiceFrom, l.heard.Code = "", ""
	l.mu.Unlock()
	l.publish()
	if resume && slices.ContainsFunc(l.apps.States(), func(s apps.State) bool {
		return s.ID == from && s.Status == apps.StatusRunning
	}) {
		_ = l.apps.Open(from)
	}
}

// Volume changes that of the PC: "up", "down" or "mute".
func (l *Launcher) Volume(change string) error {
	switch change {
	case "mute":
		return volume.ToggleMute()
	case "up", "down":
		for range volumeSteps {
			if err := volume.Step(change == "up"); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("unknown change %q", change)
}
