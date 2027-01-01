package main

import (
	"context"
	"fmt"
	"path/filepath"

	"tivilauncher/internal/files"
	"tivilauncher/internal/media"
	"tivilauncher/internal/remotemic"
	"tivilauncher/internal/stage"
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
		Names: l.voiceNames,
		Model: func() string {
			l.mu.Lock()
			defer l.mu.Unlock()
			return l.cfg.Assistant.Recognition
		},
		Remote: &remotemic.Source{Log: l.log.With("source", "remotemic")},
		Changed: func(s voice.State) {
			l.mu.Lock()
			l.heard.State = s
			l.mu.Unlock()
			l.publish()
		},
	})
	l.heard.Available = l.voice.Available()
	l.recognitions = voice.Models(filepath.Join(data, "whisper"))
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
	l.hush() // the microphone would hear it
	l.StopNoise()
	l.names.refresh(l)
	l.voice.Prepare() // before the home screen shows: the user already speaks
	l.CancelPending()
	l.setMenu(Menu{})
	l.closePanel()
	l.closeList()
	if layer := l.layer(); layer != stage.Page && layer != stage.Home {
		l.arrange(func(s *stage.Stage) { s.Over(stage.Card) })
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
	l.listening(true)
	defer l.listening(false)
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
		if !app.Hidden && !l.absent(app) {
			names = append(names, voice.App{ID: app.ID, Name: app.Name})
		}
	}
	if intent, ok := voice.ParseRadio(text, l.stationNames()); ok {
		return intent
	}
	if intent, ok := voice.ParseNoise(text); ok {
		return intent
	}
	intent := voice.Parse(text, names, l.favourites()...)
	// "Ferme la vidéo" is about the one that plays, not about the tile of the videos,
	// which cannot be closed.
	if (intent.Kind == voice.Close || intent.Kind == voice.Corner) && intent.App == files.Videos.ID && l.isOpen(videoID) {
		intent.App = videoID
	}
	return intent
}

// favourites are the sites kept in the browser, to open them by name.
func (l *Launcher) favourites() (list []voice.Favourite) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, site := range l.web.kept.Sites {
		list = append(list, voice.Favourite{Name: site.Name, Address: site.URL})
	}
	return list
}

// CloseVoice gives up on listening, or forgets why nothing was understood. With
// resume, the application under the microphone gets the remote back.
func (l *Launcher) CloseVoice(resume bool) {
	l.mu.Lock()
	l.stopVoice()
	l.heard.Code = ""
	l.mu.Unlock()
	l.publish()
	if resume && l.layer() == stage.Card {
		l.ReturnToApp()
	}
}

// SetVolume chooses the volume of the PC, in percent.
func (l *Launcher) SetVolume(percent int) error { return volume.Set(percent) }

// Control acts on what the application under the microphone plays: "pause", "play",
// "next" or "previous". It gives false when nothing could be done.
func (l *Launcher) Control(action string) (bool, error) {
	if action == "pause" && l.radio.Playing() {
		l.StopRadio()
		return true, nil
	}
	l.mu.Lock()
	id := l.multi.stage.Main()
	l.mu.Unlock()
	if music := l.cast.music.Music(); music != nil && (id == "" || l.layer() == stage.Page) {
		return l.controlHeard(*music, action), nil
	}
	if id == "" {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), pauseTimeout)
	defer cancel()
	exe := l.apps.Exe(id)
	var done int
	var err error
	switch action {
	case "pause":
		done, err = media.Pause(ctx, exe)
	case "play":
		done, err = media.Resume(ctx, exe)
	case "next", "previous":
		done, err = media.Skip(ctx, exe, action == "next")
	default:
		return false, fmt.Errorf("unknown action %q", action)
	}
	if err != nil {
		l.log.Warn("cannot control the application", "app", id, "action", action, "error", err)
	}
	return done > 0, nil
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
