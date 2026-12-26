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

func (f *fakeSystem) focus(window) bool { f.focused++; return true }
func (f *fakeSystem) exited() bool      { return f.exits }
func (f *fakeSystem) kill()             { f.killed = true }
func (f *fakeSystem) release()          { f.released = true }

func setup(sys *fakeSystem) (m *Manager, closed *int) {
	closed = new(int)
	m = newManager([]config.App{{ID: "a"}}, sys, slog.New(slog.DiscardHandler), func() {}, func() { *closed++ })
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
		if !sys.killed || *closed != 0 {
			t.Errorf("killed = %v, closed = %d", sys.killed, *closed)
		}
		sys.set(0)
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
