package main

import (
	"errors"
	"time"

	"tivilauncher/internal/keyboard"
	"tivilauncher/internal/power"
	"tivilauncher/internal/sleeptimer"
	"tivilauncher/internal/stage"
	"tivilauncher/internal/volume"
)

// systemVolume is that of the PC, for the sleep timer.
type systemVolume struct{}

func (systemVolume) Level() (float32, error)      { return volume.Level() }
func (systemVolume) SetLevel(level float32) error { return volume.SetLevel(level) }

// noVolume leaves the sound alone, until main says otherwise.
type noVolume struct{}

func (noVolume) Level() (float32, error) { return 0, errors.New("no volume") }
func (noVolume) SetLevel(float32) error  { return errors.New("no volume") }

// newSleeper prepares a launcher that can neither sleep the PC, touch its
// sound nor close an application: main_windows.go gives it what does.
func (l *Launcher) newSleeper() {
	l.suspend, l.pauseAll = func() error { return errors.New("this launcher cannot sleep") }, func() {}
	l.screenOff = func() error { return errors.New("this launcher cannot turn the screen off") }
	l.finish = func(string) {}
	l.sleeper = l.newTimer(noVolume{})
}

func (l *Launcher) newTimer(sound sleeptimer.Volume) *sleeptimer.Timer {
	return sleeptimer.New(time.Now, sound, l.sleepAtEnd, l.sleepChanged, l.log.With("source", "sleep"))
}

// darkMargin lets the screen show black, and the mouse rest, before it turns off.
const darkMargin = 500 * time.Millisecond

// turnScreenOff waits for the button to be up: its release would turn the screen on.
func (l *Launcher) turnScreenOff() error {
	keyboard.WaitReleased(releaseWait)
	time.Sleep(darkMargin)
	l.mu.Lock()
	black := l.menu.Black
	l.mu.Unlock()
	if !black {
		return nil // the user is back already
	}
	return power.ScreenOff()
}

// SetSleepTimer puts the PC to sleep in so many minutes. 0 stops the timer.
func (l *Launcher) SetSleepTimer(minutes int) error { return l.sleeper.Set(minutes) }

// HideSleepWarning closes the notice of the last minute. The timer goes on.
func (l *Launcher) HideSleepWarning() {
	l.sleeper.Dismiss()
	if l.layer() == stage.Card {
		l.ReturnToApp()
	}
}

// sleepChanged brings the notice of the last minute above an application.
func (l *Launcher) sleepChanged() {
	if l.sleeper.State().Warning && l.layer() == stage.App {
		l.arrange(func(s *stage.Stage) { s.Over(stage.Card) })
		return
	}
	l.publish()
}

// sleepAtEnd is the end of the sleep timer.
func (l *Launcher) sleepAtEnd() {
	if l.updating() {
		return // the programs are being replaced
	}
	l.log.Info("sleep timer over")
	l.hush()
	l.CloseVoice(false)
	l.CancelPending()
	l.Cancel()
	if err := l.sleepNow(); err != nil {
		l.log.Error("the sleep timer could not put the PC to sleep", "error", err)
		l.setMenu(Menu{Open: true, Failed: true})
	}
}

// sleepNow pauses what plays and sleeps. It returns once the PC is awake.
func (l *Launcher) sleepNow() error {
	l.setMenu(Menu{})
	l.StopRadio()
	l.arrange((*stage.Stage).Leave) // so that the PC wakes up on the home screen
	l.pauseAll()                    // the small picture as well
	if err := l.suspend(); err != nil {
		return err
	}
	l.log.Info("awake")
	l.showHome()
	l.refreshAll()
	return nil
}
