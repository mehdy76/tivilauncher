package apps

import (
	"errors"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"tivilauncher/internal/config"
)

type fakeSystem struct {
	mu        sync.Mutex
	missing   bool
	startErr  error
	win       window
	appearsIn time.Duration // 0 = never
	exits     bool
	starts    int
	args      []string // of the last start
	focused   int
	killed    bool
	released  bool
	onFound   func()
	obeys     bool // closes when asked to
	lingers   bool // its process outlives its window
	asked     int
	adopted   int
	placed    Place
	asks      window // needs an answer first
	playing   bool
	running   window // of a game
	lifted    int
	raised    int
	sunk      int
}

func (f *fakeSystem) installed(config.App) bool { return !f.missing }

func (f *fakeSystem) start(app config.App) (process, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
	f.args = app.Args
	if f.startErr != nil {
		return nil, f.startErr
	}
	if f.appearsIn > 0 {
		time.AfterFunc(f.appearsIn, func() { f.set(1) })
	}
	return f, nil
}

func (f *fakeSystem) set(w window) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.win = w
}

func (f *fakeSystem) find(config.App) window {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.win != 0 && f.onFound != nil {
		f.onFound()
	}
	return f.win
}

func (f *fakeSystem) focus(window) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.focused++
	return true
}

func (f *fakeSystem) focusedTimes() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.focused
}

func (f *fakeSystem) kill()    { f.killed = true; f.set(0) }
func (f *fakeSystem) release() { f.released = true }

func (f *fakeSystem) exited() bool { return f.exits || (f.asked > 0 && f.obeys && !f.lingers) }

func (f *fakeSystem) prompt(config.App) window { return f.asks }

func (f *fakeSystem) busy(config.App) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.playing
}

func (f *fakeSystem) play(yes bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.playing = yes
}

func (*fakeSystem) strays(window, Place) bool       { return false }
func (f *fakeSystem) game(config.App) window        { return f.running }
func (f *fakeSystem) lift(window) error             { f.lifted++; return nil }
func (f *fakeSystem) onTop(window) error            { f.raised++; return nil }
func (f *fakeSystem) sink(window) error             { f.sunk++; return nil }
func (f *fakeSystem) place(_ window, p Place) error { f.placed = p; return nil }

func (f *fakeSystem) ask(config.App) {
	f.asked++
	if f.obeys {
		time.AfterFunc(500*time.Millisecond, func() { f.set(0) })
	}
}

func (f *fakeSystem) owner(config.App) process { f.adopted++; return f }

// setup counts the calls to closed for the active application.
func setup(sys *fakeSystem) (m *Manager, closed *int) {
	closed = new(int)
	m = newManager([]config.App{{ID: "a"}}, sys, slog.New(slog.DiscardHandler), func() {}, func(id string, wasActive bool) {
		if id == "a" && wasActive {
			*closed++
		}
	})
	return m, closed
}

func expect(t *testing.T, m *Manager, status Status, reason Reason) {
	t.Helper()
	synctest.Wait()
	if got := m.States()[0]; got.Status != status || got.Reason != reason {
		t.Fatalf("state = %+v, want %s %s", got, status, reason)
	}
}

func TestOpenThenClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{appearsIn: 3 * time.Second}
		m, closed := setup(sys)
		_ = m.Open("a")
		_ = m.Open("a") // a second press while starting
		expect(t, m, StatusStarting, "")
		time.Sleep(4 * time.Second)
		expect(t, m, StatusRunning, "")
		if sys.starts != 1 || sys.focused != 1 {
			t.Errorf("starts = %d, focused = %d", sys.starts, sys.focused)
		}

		sys.set(0) // recreated window
		time.Sleep(500 * time.Millisecond)
		sys.set(2)
		time.Sleep(5 * time.Second)
		expect(t, m, StatusRunning, "")

		sys.set(0)
		time.Sleep(3 * time.Second)
		expect(t, m, StatusIdle, "")
		if *closed != 1 || sys.killed || !sys.released {
			t.Errorf("closed = %d, killed = %v, released = %v", *closed, sys.killed, sys.released)
		}
	})
}

func TestReturnAndReopen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{appearsIn: time.Second}
		m, closed := setup(sys)
		_ = m.Open("a")
		time.Sleep(2 * time.Second)
		m.LeaveApp()
		expect(t, m, StatusRunning, "")
		_ = m.Open("a")
		if sys.starts != 1 || sys.focused != 2 {
			t.Errorf("starts = %d, focused = %d", sys.starts, sys.focused)
		}
		m.LeaveApp()
		sys.set(0)
		time.Sleep(3 * time.Second)
		expect(t, m, StatusIdle, "")
		if *closed != 0 {
			t.Error("home was forced although the user was already there")
		}
	})
}

func TestOpenWith(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{appearsIn: time.Second}
		m, _ := setup(sys)
		for i, link := range []string{"first", "second"} {
			if err := m.OpenWith("a", link); err != nil {
				t.Fatal(err)
			}
			time.Sleep(2 * time.Second)
			expect(t, m, StatusRunning, "")
			if sys.starts != i+1 || len(sys.args) != 1 || sys.args[0] != link || sys.focused != i+1 || sys.killed {
				t.Errorf("%s: %+v", link, sys)
			}
		}
		if err := m.Tell("a", "third"); err != nil || sys.starts != 3 || sys.args[0] != "third" || sys.focused != 2 {
			t.Errorf("told: %v, %+v", err, sys)
		}
		time.Sleep(2 * time.Second)
		if m.OpenWith("x") == nil {
			t.Error("opened an unknown application")
		}
		sys.set(0)
		time.Sleep(3 * time.Second)
	})
}

func TestAdoptsRunningInstance(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{win: 7}
		m, _ := setup(sys)
		_ = m.Open("a")
		expect(t, m, StatusRunning, "")
		if sys.starts != 0 || sys.focused != 1 {
			t.Errorf("starts = %d, focused = %d", sys.starts, sys.focused)
		}
		sys.set(0)
		time.Sleep(3 * time.Second)
	})
}

func TestHomeCancelsStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{}
		m, closed := setup(sys)
		_ = m.Open("a")
		time.Sleep(time.Second)
		m.LeaveApp()
		expect(t, m, StatusIdle, "")
		if !sys.killed || *closed != 0 || sys.focused != 0 {
			t.Errorf("killed = %v, closed = %d, focused = %d", sys.killed, *closed, sys.focused)
		}
	})
}

func TestFailures(t *testing.T) {
	for name, c := range map[string]struct {
		sys    *fakeSystem
		after  time.Duration
		reason Reason
	}{
		"missing":   {&fakeSystem{missing: true}, 0, ReasonNotInstalled},
		"refused":   {&fakeSystem{startErr: errors.New("no")}, 0, ReasonLaunchFailed},
		"exits":     {&fakeSystem{exits: true}, 3 * time.Second, ReasonExited},
		"no window": {&fakeSystem{}, 16 * time.Second, ReasonTimeout},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, _ := setup(c.sys)
				_ = m.Open("a")
				time.Sleep(c.after)
				expect(t, m, StatusError, c.reason)
				_ = m.Open("a") // OK retries
				if got := m.States()[0].Status; got != StatusStarting {
					t.Errorf("after retry: %s", got)
				}
				m.LeaveApp()
				synctest.Wait()
				time.Sleep(20 * time.Second)
			})
		})
	}
}

func TestHandover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{exits: true, appearsIn: 1500 * time.Millisecond}
		m, _ := setup(sys)
		_ = m.Open("a")
		time.Sleep(2 * time.Second)
		expect(t, m, StatusRunning, "")
		sys.set(0)
		time.Sleep(3 * time.Second)
	})
}

func TestUnknownApp(t *testing.T) {
	m, _ := setup(&fakeSystem{})
	if err := m.Open("nope"); !errors.Is(err, ErrUnknown) {
		t.Errorf("err = %v", err)
	}
}

func TestClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{appearsIn: time.Second}
		m, closed := setup(sys)
		m.Close("a") // not running
		_ = m.Open("a")
		time.Sleep(2 * time.Second)
		expect(t, m, StatusRunning, "")
		m.LeaveApp()
		var both sync.WaitGroup
		both.Go(func() { m.Close("a") })
		both.Go(func() { m.Close("a") })
		both.Wait()
		if sys.asked != 1 || !sys.killed || *closed != 0 {
			t.Errorf("asked = %d, killed = %v, closed = %d", sys.asked, sys.killed, *closed)
		}
		_ = m.Open("a") // at once
		time.Sleep(2 * time.Second)
		expect(t, m, StatusRunning, "")
		if sys.starts != 2 {
			t.Errorf("starts = %d", sys.starts)
		}
		sys.set(0)
		time.Sleep(3 * time.Second)
	})
}

func TestHomeJustAsTheWindowAppears(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{appearsIn: time.Second}
		m, closed := setup(sys)
		sys.onFound = func() { m.LeaveApp() }
		_ = m.Open("a")
		time.Sleep(3 * time.Second)
		expect(t, m, StatusIdle, "")
		if !sys.killed || sys.focused != 0 || *closed != 0 {
			t.Errorf("killed = %v, focused = %d, closed = %d", sys.killed, sys.focused, *closed)
		}
	})
}

func TestDisposable(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{appearsIn: time.Second}
		m, closed := setup(sys)
		m.apps[0].Disposable = true
		_ = m.Open("a")
		time.Sleep(2 * time.Second)
		sys.set(0)
		time.Sleep(watchPoll)
		expect(t, m, StatusIdle, "")
		if !sys.killed || *closed != 1 {
			t.Errorf("killed = %v, closed = %d", sys.killed, *closed)
		}
	})
}

func TestCloseHowItGoes(t *testing.T) {
	for name, c := range map[string]struct {
		obeys, lingers, disposable bool
		killed                     bool
		takes                      time.Duration
	}{
		"obeys":      {true, false, false, false, 500 * time.Millisecond},
		"refuses":    {false, false, false, true, closeTimeout},
		"lingers":    {true, true, false, true, closeTimeout},
		"disposable": {true, true, true, true, 500 * time.Millisecond},
	} {
		for _, adopted := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					sys := &fakeSystem{appearsIn: time.Second, obeys: c.obeys, lingers: c.lingers}
					if adopted {
						sys.win = 7
					}
					m, closed := setup(sys)
					m.apps[0].Disposable = c.disposable
					_ = m.Open("a")
					time.Sleep(2 * time.Second)
					if m.Active() != "a" {
						t.Errorf("active = %q", m.Active())
					}
					start := time.Now()
					m.Close("a")
					if took := time.Since(start); took < c.takes || took > c.takes+closePoll {
						t.Errorf("took %v", took)
					}
					expect(t, m, StatusIdle, "")
					if sys.killed != c.killed || sys.released == c.killed || *closed != 1 || m.Active() != "" || (sys.adopted == 1) != adopted {
						t.Errorf("closed = %d, active = %q, %+v", *closed, m.Active(), sys)
					}
				})
			})
		}
	}
}

// The game is what the user goes back to, and its size is not ours to change.
func TestPlaceAGame(t *testing.T) {
	sys := &fakeSystem{win: 7, running: 9}
	m, _ := setup(sys)
	if err := m.Place("a", Full); err != nil || sys.placed != Full || sys.lifted != 1 || sys.sunk != 0 {
		t.Errorf("full screen: %v, %+v", err, sys)
	}
	if m.Front("a") != 9 || m.Window("a") != 7 || m.Front("x") != 0 {
		t.Errorf("in front: %d, %d", m.Front("a"), m.Window("a"))
	}
	if err := m.Place("a", TopLeft); err != nil || sys.placed != TopLeft || sys.lifted != 1 || sys.sunk != 1 {
		t.Errorf("corner: %v, %+v", err, sys)
	}
	sys.win = 0
	if err := m.Place("a", Full); err != nil || sys.lifted != 2 {
		t.Errorf("Big Picture hidden: %v, %+v", err, sys)
	}
	sys.win, sys.running = 7, 0
	if m.Front("a") != 7 {
		t.Errorf("without the game: %d", m.Front("a"))
	}
}

// Steam hands over to the one already running, may ask to sign in, and is not closed
// while a game hides it.
func TestSteam(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{exits: true, obeys: true, asks: 5, appearsIn: 20 * time.Second}
		m, closed := setup(sys)
		m.apps[0].Exe = `C:\Steam\steam.exe`
		_ = m.Open("a")
		time.Sleep(19 * time.Second)
		expect(t, m, StatusStarting, "")
		if n := sys.focusedTimes(); n != 1 || sys.raised != 1 {
			t.Errorf("the question came to the front %d times", n)
		}
		time.Sleep(2 * time.Second)
		expect(t, m, StatusRunning, "")

		sys.play(true)
		sys.set(0)
		time.Sleep(time.Minute)
		expect(t, m, StatusRunning, "")
		sys.play(false)
		time.Sleep(3 * time.Second)
		expect(t, m, StatusIdle, "")
		if *closed != 1 || sys.killed {
			t.Errorf("closed = %d, killed = %v", *closed, sys.killed)
		}

		_ = m.Open("a")
		time.Sleep(21 * time.Second)
		m.Close("a")
		expect(t, m, StatusIdle, "")
		if sys.asked != 1 || sys.adopted != 1 || sys.killed {
			t.Errorf("asked = %d, adopted = %d, killed = %v", sys.asked, sys.adopted, sys.killed)
		}
	})
}

func TestSteamThatNeverShowsIsNotKilled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{}
		m, _ := setup(sys)
		m.apps[0].Exe = "steam.exe"
		_ = m.Open("a")
		time.Sleep(4 * time.Minute)
		expect(t, m, StatusError, ReasonTimeout)
		if sys.killed || !sys.released {
			t.Errorf("killed = %v, released = %v", sys.killed, sys.released)
		}
	})
}

// An application that nobody opened from here.
func TestCloseStranger(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{win: 7, obeys: true}
		m, closed := setup(sys)
		m.Close("a")
		m.Close("unknown")
		if sys.asked != 1 || sys.adopted != 1 || sys.killed || *closed != 0 {
			t.Errorf("closed = %d, %+v", *closed, sys)
		}
	})
}

func TestCloseWhileStarting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{}
		m, closed := setup(sys)
		_ = m.Open("a")
		time.Sleep(time.Second)
		m.Close("a")
		expect(t, m, StatusIdle, "")
		if !sys.killed || *closed != 0 {
			t.Errorf("killed = %v, closed = %d", sys.killed, *closed)
		}
	})
}

// What closed calls must not wait for the application that has just closed.
func TestCloseFromClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sys := &fakeSystem{appearsIn: time.Second, obeys: true}
		var m *Manager
		var ids []string
		m = newManager([]config.App{{ID: "a"}}, sys, slog.New(slog.DiscardHandler), func() { m.States() }, func(id string, wasActive bool) {
			ids = append(ids, id)
			m.Close(id)
			m.LeaveApp()
			_ = m.Place(id, Full)
			if wasActive {
				t.Error("active although the user had left")
			}
		})
		_ = m.Open("a")
		time.Sleep(2 * time.Second)
		if m.LeaveApp() != "a" || m.Active() != "" {
			t.Error("still active")
		}
		m.Close("a")
		synctest.Wait()
		if len(ids) != 1 || ids[0] != "a" {
			t.Errorf("closed: %v", ids)
		}
	})
}

func TestPlaceAndWindow(t *testing.T) {
	sys := &fakeSystem{}
	m, _ := setup(sys)
	if err := m.Place("a", TopLeft); !errors.Is(err, ErrNoWindow) || m.Window("a") != 0 {
		t.Errorf("without a window: %v", err)
	}
	sys.win = 7
	if err := m.Place("a", TopLeft); err != nil || sys.placed != TopLeft || m.Window("a") != 7 || sys.focused != 0 {
		t.Errorf("%v, %+v", err, sys)
	}
	if err := m.Place("x", Full); !errors.Is(err, ErrUnknown) || m.Window("x") != 0 || m.Exe("x") != "" {
		t.Errorf("unknown application: %v", err)
	}
}

func TestAdopt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := &fakeSystem{}
		closed := ""
		m := newManager([]config.App{{ID: "a", Disposable: true}}, f, slog.New(slog.DiscardHandler), func() {}, func(id string, _ bool) { closed = id })
		if err := m.Adopt("a"); !errors.Is(err, ErrNoWindow) || f.starts != 0 {
			t.Fatalf("without a window: %v, started %d times", err, f.starts)
		}
		f.set(1)
		if err := errors.Join(m.Adopt("a"), m.Adopt("a")); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if s := m.States()[0].Status; s != StatusRunning || f.starts != 0 || f.focused != 0 || m.Active() != "" {
			t.Errorf("%s, started %d times, focused %d times, active %q", s, f.starts, f.focused, m.Active())
		}
		f.set(0)
		time.Sleep(time.Second)
		synctest.Wait()
		if closed != "a" {
			t.Error("its end was not told")
		}
	})
}
