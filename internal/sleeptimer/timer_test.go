package sleeptimer

import (
	"errors"
	"log/slog"
	"testing"
	"time"
	_ "time/tzdata" // for the change of hour
)

// fake is the clock and the volume of the tests. Nothing here touches the PC.
type fake struct {
	now    time.Time
	level  float32
	broken bool
	slept  int
	sleep  func() // what happens while the PC sleeps
}

func (f *fake) Level() (float32, error) {
	if f.broken {
		return 0, errors.New("no output")
	}
	return f.level, nil
}

func (f *fake) SetLevel(level float32) error {
	if f.broken {
		return errors.New("no output")
	}
	f.level = level
	return nil
}

func start(now time.Time) (*fake, *Timer) {
	f := &fake{now: now, level: 0.5}
	t := New(func() time.Time { return f.now }, f, func() {
		f.slept++
		if f.sleep != nil {
			f.sleep()
		}
	}, func() {}, slog.New(slog.DiscardHandler))
	return f, t
}

var noon = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

// run passes the time, a second at a time.
func run(f *fake, t *Timer, d time.Duration) {
	for range int(d / time.Second) {
		f.now = f.now.Add(time.Second)
		t.Tick()
	}
}

func set(tb testing.TB, t *Timer, minutes int) {
	tb.Helper()
	if err := t.Set(minutes); err != nil {
		tb.Fatal(err)
	}
}

func TestEnd(t *testing.T) {
	f, timer := start(noon)
	var during float32
	f.sleep = func() { during = f.level }
	set(t, timer, 15)
	run(f, timer, 13*time.Minute+30*time.Second)
	if got := timer.State(); got != (State{Minutes: 2}) || f.level != 0.5 {
		t.Fatalf("before the last minute: %+v, volume %v", got, f.level)
	}
	run(f, timer, 30*time.Second)
	if got := timer.State(); got != (State{Minutes: 1, Warning: true}) {
		t.Fatalf("last minute: %+v", got)
	}
	run(f, timer, 30*time.Second)
	if f.level >= 0.5 || f.level < 0.25 || f.slept != 0 {
		t.Fatalf("half way down: %v, slept %d", f.level, f.slept)
	}
	run(f, timer, 30*time.Second)
	if f.slept != 1 || during > 0.12 || f.level != 0.5 || timer.State() != (State{}) {
		t.Fatalf("slept %d with %v, now %v, %+v", f.slept, during, f.level, timer.State())
	}
	run(f, timer, time.Hour)
	if f.slept != 1 {
		t.Error("slept twice")
	}
}

func TestCancelAndStay(t *testing.T) {
	f, timer := start(noon)
	set(t, timer, 30)
	run(f, timer, 10*time.Minute)
	set(t, timer, 0)
	run(f, timer, time.Hour)
	if f.slept != 0 || f.level != 0.5 || timer.State() != (State{}) {
		t.Fatalf("cancelled: slept %d, volume %v", f.slept, f.level)
	}
	set(t, timer, 15) // the notice closed: the timer goes on
	run(f, timer, 14*time.Minute+10*time.Second)
	timer.Dismiss()
	if got := timer.State(); got != (State{Minutes: 1}) {
		t.Fatalf("closed: %+v", got)
	}
	run(f, timer, 20*time.Second)
	set(t, timer, 0) // one stays
	if f.level != 0.5 {
		t.Errorf("volume not given back: %v", f.level)
	}
	run(f, timer, time.Hour)
	if f.slept != 0 {
		t.Error("slept after one stayed")
	}
	if timer.Set(-1) == nil || timer.Set(Longest+1) == nil {
		t.Error("accepted a delay out of range")
	}
}

func TestVolumeChangedByHand(t *testing.T) {
	f, timer := start(noon)
	set(t, timer, 1)
	run(f, timer, 20*time.Second)
	f.level = 0.8
	run(f, timer, 20*time.Second)
	if f.level != 0.8 {
		t.Fatalf("fought the user: %v", f.level)
	}
	set(t, timer, 0)
	if f.level != 0.8 {
		t.Errorf("their volume was replaced by %v", f.level)
	}
}

func TestWake(t *testing.T) {
	f, timer := start(noon)
	set(t, timer, 30)
	run(f, timer, 10*time.Minute)
	f.now = f.now.Add(8 * time.Hour) // slept by the button of the PC
	timer.Tick()
	run(f, timer, time.Hour)
	if f.slept != 0 || timer.State() != (State{}) {
		t.Fatalf("an old timer fired: %d, %+v", f.slept, timer.State())
	}
	set(t, timer, 1) // asleep in the middle of the last minute
	run(f, timer, 40*time.Second)
	f.now = f.now.Add(time.Hour)
	timer.Tick()
	if f.slept != 0 || f.level != 0.5 {
		t.Errorf("slept %d, volume %v", f.slept, f.level)
	}
	set(t, timer, 5) // a short sleep, past the end
	f.now = f.now.Add(5*time.Minute + 20*time.Second)
	timer.Tick()
	if f.slept != 0 {
		t.Error("fired after waking")
	}
}

func TestVolumeAfterWaking(t *testing.T) {
	f, timer := start(noon)
	f.sleep = func() { f.now, f.broken = f.now.Add(8*time.Hour), true }
	set(t, timer, 1)
	run(f, timer, time.Minute)
	if f.slept != 1 || f.level == 0.5 {
		t.Fatalf("slept %d, volume %v", f.slept, f.level)
	}
	f.broken = false // the TV is back a few seconds later
	timer.Tick()
	if f.level != 0.5 {
		t.Errorf("volume not given back: %v", f.level)
	}
}

// Sleeping from the menu takes the timer off, and keeps the volume down until
// the PC is awake.
func TestTake(t *testing.T) {
	f, timer := start(noon)
	set(t, timer, 1)
	run(f, timer, 30*time.Second)
	low := f.level
	awake := timer.Take()
	run(f, timer, time.Hour)
	if f.slept != 0 || f.level != low {
		t.Fatalf("slept %d, volume %v", f.slept, f.level)
	}
	awake()
	if f.level != 0.5 {
		t.Errorf("volume %v", f.level)
	}
}

func TestMidnightAndChangeOfHour(t *testing.T) {
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	for name, from := range map[string]time.Time{
		"midnight": time.Date(2026, 12, 27, 23, 45, 0, 0, paris),
		"summer":   time.Date(2027, 3, 28, 1, 45, 0, 0, paris),  // 2:00 becomes 3:00
		"winter":   time.Date(2026, 10, 25, 2, 45, 0, 0, paris), // 3:00 becomes 2:00
	} {
		f, timer := start(from)
		set(t, timer, 30)
		run(f, timer, 30*time.Minute-time.Second)
		if f.slept != 0 {
			t.Errorf("%s: too early", name)
		}
		run(f, timer, time.Second)
		if f.slept != 1 {
			t.Errorf("%s: slept %d", name, f.slept)
		}
	}
}
