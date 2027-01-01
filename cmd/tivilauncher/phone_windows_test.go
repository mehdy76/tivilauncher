package main

import (
	"log/slog"
	"testing"
	"time"

	"tivilauncher/internal/config"
	"tivilauncher/internal/phone"
)

func TestPhones(t *testing.T) {
	at := testPaths(t)
	l := newLauncher(config.DefaultLauncher(), false, at, slog.New(slog.DiscardHandler))
	l.emit, l.showHome = func(Snapshot) {}, func() {}
	if s := l.Snapshot().Phone; s.Enabled || s.Code != "" {
		t.Errorf("phones are allowed before being asked for: %+v", s)
	}
	enabled := func() bool {
		saved, err := config.LoadLauncher(at.config)
		if err != nil {
			t.Fatal(err)
		}
		return saved.Phone.Enabled
	}
	if err := l.Show("phone"); err != nil || !enabled() || l.Snapshot().Phone.Code == "" {
		t.Errorf("no code to pair with: %+v, %v", l.Snapshot().Phone, err)
	}
	if err := l.Show("settings"); err != nil || l.Snapshot().Phone.Code != "" || !enabled() {
		t.Errorf("the code outlives its screen: %+v, %v", l.Snapshot().Phone, err)
	}
	if err := l.ForgetPhones(); err != nil || enabled() || l.Snapshot().Phone.Enabled {
		t.Errorf("still allowed: %v", err)
	}
	for _, name := range phone.Keys {
		_, key := phoneKeys[name]
		if !key && name != "home" && name != "power" && name != "volume-up" && name != "volume-down" && name != "mute" && name != "ok-long" && name != "home-long" {
			t.Errorf("%s does nothing", name)
		}
	}
	if l.UsePhoneCard("x") == nil {
		t.Error("accepted an unknown network card")
	}
	if l.phonePress("x") == nil {
		t.Error("accepted an unknown button")
	}
}

func TestOnlyOneMicrophoneAtATime(t *testing.T) {
	l := newLauncher(config.DefaultLauncher(), false, testPaths(t), slog.New(slog.DiscardHandler))
	first, second := &phone.Microphone{}, &phone.Microphone{}
	l.spoken = first
	if l.dropSpoken(second) || l.spoken != first {
		t.Error("a late phone took the place of another one")
	}
	if !l.dropSpoken(first) || l.spoken != nil {
		t.Error("still waiting for a phone that gave up")
	}
}

func TestPhoneNoise(t *testing.T) {
	var n buttonNoise
	start := time.Now()
	for i, step := range []struct {
		name string
		at   time.Duration
		want bool
	}{
		{"up", 0, true},
		{"up", 110 * time.Millisecond, false}, // held
		{"up", 220 * time.Millisecond, false},
		{"down", 250 * time.Millisecond, true},
		{"down", 600 * time.Millisecond, true},
	} {
		if got := n.sounds(step.name, start.Add(step.at)); got != step.want {
			t.Errorf("step %d: %v, want %v", i, got, step.want)
		}
	}
}
