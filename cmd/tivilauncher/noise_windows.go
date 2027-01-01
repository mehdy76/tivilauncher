package main

import (
	"context"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tivilauncher/internal/assistant"
	"tivilauncher/internal/fart"
	"tivilauncher/internal/noise"
	"tivilauncher/internal/secret"
)

const (
	noisePath     = "/noise/"
	noiseMakes    = "making"
	noisePlays    = "playing"
	noiseFailed   = "failed"
	noiseNone     = "none" // why: there is no last one
	noisePicture  = 4 * time.Second
	noiseLinger   = 700 * time.Millisecond // the picture, after the sound
	noiseShortest = 2500 * time.Millisecond
	noiseReads    = 6 * time.Second // why there is none
)

// NoiseView is the noise that the user asked for, while it is made, then heard.
type NoiseView struct {
	Status string    `json:"status"` // "" for none
	Code   string    `json:"code"`   // why it failed: one of assistant.Code, or noiseNone
	Asked  string    `json:"asked"`
	Title  string    `json:"title"`
	Word   string    `json:"word"` // as in a comic
	Emoji  string    `json:"emoji"`
	Image  string    `json:"image"` // the animated emoji, or ""
	Move   string    `json:"move"`
	Hue    int       `json:"hue"`
	Levels []float64 `json:"levels"` // noise.Steps of them for a second
}

// noiseMaker is under the mutex of the launcher.
type noiseMaker struct {
	view    NoiseView
	stop    context.CancelFunc
	run     int // which one is the latest
	last    NoiseView
	sound   noise.Sound
	picture []byte
}

// playNoise starts a sound, or stops it without any.
func playNoise(wav []byte) {
	if wav == nil {
		fart.Stop()
		return
	}
	fart.PlayThis(fart.Loud, wav)
}

func (l *Launcher) groqKey() string {
	key, err := secret.File(filepath.Join(l.dataDir, assistant.KeyFile("groq"))).Load()
	if err != nil {
		l.log.Error("cannot read the key", "engine", "groq", "error", err)
	}
	return string(key)
}

// MakeNoise makes what the user asks for, or the last one again without any text. It
// returns once the noise is over. Another one takes its place.
func (l *Launcher) MakeNoise(ctx context.Context, asked string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	l.mu.Lock()
	if l.noise.stop != nil {
		l.noise.stop()
	}
	l.noise.stop = cancel
	l.noise.run++
	run, heard := l.noise.run, l.noise.view.Status == noisePlays
	l.noise.view = NoiseView{Status: noiseMakes, Asked: asked}
	view, sound := l.noise.last, l.noise.sound
	model := l.cfg.Assistant.GroqModel
	l.mu.Unlock()
	if heard {
		l.soundNoise(nil)
	}
	l.publish()
	defer l.showNoise(run, NoiseView{})

	if asked != "" {
		var code assistant.Code
		if view, sound, code = l.inventNoise(ctx, run, asked, model); code != "" {
			view = NoiseView{Status: noiseFailed, Code: string(code), Asked: asked}
		}
	} else if view.Status == "" {
		view = NoiseView{Status: noiseFailed, Code: noiseNone}
	}
	if ctx.Err() != nil || !l.showNoise(run, view) {
		return
	}
	stays := noiseReads
	if view.Status == noisePlays {
		l.soundNoise(sound.WAV) // asked for: louder than the buttons
		stays = max(time.Duration(sound.Seconds*float64(time.Second))+noiseLinger, noiseShortest)
	}
	select {
	case <-ctx.Done():
		l.mu.Lock()
		latest := l.noise.run == run // else the next one stopped it
		l.mu.Unlock()
		if latest && view.Status == noisePlays {
			l.soundNoise(nil)
		}
	case <-time.After(stays):
	}
}

// inventNoise asks Groq how it sounds. The code is empty when it worked.
func (l *Launcher) inventNoise(ctx context.Context, run int, asked, model string) (NoiseView, noise.Sound, assistant.Code) {
	l.mu.Lock()
	language := l.cfg.UI.Language
	l.mu.Unlock()
	question := "Language of the user: " + language + ". The noise: " + asked
	answer, err := l.writeRecipe(ctx, model, question)
	if err != nil {
		if ctx.Err() == nil {
			l.log.Warn("no recipe for the noise", "error", err)
		}
		return NoiseView{}, noise.Sound{}, assistant.CodeOf(err)
	}
	recipe, err := noise.Read(answer)
	if err != nil {
		l.log.Warn("cannot make the noise", "error", err)
		return NoiseView{}, noise.Sound{}, assistant.Failed
	}
	sound := recipe.Play()
	wait, cancel := context.WithTimeout(ctx, noisePicture)
	defer cancel()
	picture, err := recipe.Animated(wait, l.noiseClient)
	if err != nil && ctx.Err() == nil {
		l.log.Warn("no animated picture for the noise", "error", err)
	}
	view := NoiseView{Status: noisePlays, Asked: asked, Title: recipe.Title, Word: recipe.Word, Emoji: picture.Emoji, Move: recipe.Move, Hue: recipe.Hue, Levels: sound.Levels}
	if picture.Data != nil {
		view.Image = noisePath + strconv.Itoa(run)
	}
	l.mu.Lock()
	if l.noise.run == run {
		l.noise.last, l.noise.sound, l.noise.picture = view, sound, picture.Data
	}
	l.mu.Unlock()
	return view, sound, ""
}

// showNoise does nothing, and tells it, when another noise took the place of this one.
func (l *Launcher) showNoise(run int, view NoiseView) bool {
	l.mu.Lock()
	latest := l.noise.run == run
	if latest {
		l.noise.view = view
	}
	l.mu.Unlock()
	if latest {
		l.publish()
	}
	return latest
}

// StopNoise ends the noise, whether it is being made or heard.
func (l *Launcher) StopNoise() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.noise.stop != nil {
		l.noise.stop()
	}
}

// noiseTool lets the assistant make one. It answers at once: the noise comes later.
func (l *Launcher) noiseTool() func(string) {
	if l.groqKey() == "" {
		return nil
	}
	return func(asked string) { go l.MakeNoise(context.Background(), asked) }
}

// noisePictures serves the picture of the last noise to the page.
func (l *Launcher) noisePictures(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, noisePath) {
			next.ServeHTTP(w, r)
			return
		}
		l.mu.Lock()
		picture, known := l.noise.picture, l.noise.last.Image == r.URL.Path
		l.mu.Unlock()
		if !known || picture == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(picture)
	})
}
