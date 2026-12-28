package main

import (
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/config"
	"tivilauncher/internal/folders"
	"tivilauncher/internal/programs"
	"tivilauncher/internal/shell"
	"tivilauncher/internal/x11"
)

const (
	endTimeout     = 3 * time.Second
	bridgeFirst    = time.Second // before it starts again, twice as long each time
	bridgeLast     = time.Minute
	bridgeSteady   = time.Minute // it ran that long: the next failure is a new one
	orphanInterval = 10 * time.Second
	repeatInterval = 2 * time.Second
	focusInterval  = 500 * time.Millisecond
	repeatMargin   = time.Second // for the X server to see the new keyboard
)

// keyRepeat is the time before a key held repeats, in milliseconds, then how many times a
// second.
var keyRepeat = []string{"r", "rate", "400", "11"}

func init() {
	// The launcher ends with the thread that started it, see launch: the main one
	// lasts as long as this program.
	runtime.LockOSThread()
}

// family is every program of the session: they end along with this one, whatever they
// started and left behind.
type family struct {
	log    *slog.Logger
	bridge string
	renew  chan struct{} // the programs may have been replaced
	once   sync.Once

	mu    sync.Mutex
	ended bool
	mine  map[int]bool // processes that somebody waits for
}

// newFamily also keeps the bridge running: Windows has a scheduled task for that.
func newFamily(log *slog.Logger, dir string) (*family, error) {
	f := &family{log: log, bridge: filepath.Join(dir, programs.Bridge), renew: make(chan struct{}, 1), mine: make(map[int]bool)}
	err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	go func() {
		log.Info("the session ends", "signal", (<-stop).String())
		f.end()
		os.Exit(0)
	}()
	go f.reap()
	go f.keepBridge()
	if !shell.HasDesktop() {
		go f.repeatKeys()
		go f.keepFocus()
	}
	return f, err
}

var errEnding = errors.New("the session ends")

// start starts a program that wait waits for.
func (f *family) start(cmd *exec.Cmd) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ended {
		return errEnding
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	f.mine[cmd.Process.Pid] = true
	return nil
}

func (f *family) wait(cmd *exec.Cmd) (int, error) {
	err := cmd.Wait()
	f.mu.Lock()
	delete(f.mine, cmd.Process.Pid)
	f.mu.Unlock()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), nil // -1 after a signal
	}
	return 0, err
}

func (f *family) launch(path string) (int, error) {
	select {
	case f.renew <- struct{}{}: // an update may be why the launcher starts again
	default:
	}
	cmd := exec.Command(path)
	// Even if this program is killed: started again, it could not start a second one.
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := f.start(cmd); err != nil {
		return 0, err
	}
	return f.wait(cmd)
}

// startProgram does not minimise the window, as on Windows: the launcher puts its own
// above once it is ready.
func (f *family) startProgram(program config.Program) error {
	path, err := config.Expand(program.Exe)
	if err != nil {
		return err
	}
	cmd := exec.Command(path, program.Args...)
	if err := f.start(cmd); err != nil {
		return err
	}
	go func() { _, _ = f.wait(cmd) }()
	return nil
}

// keepBridge runs the bridge, and starts it again when it stops or when an update has
// replaced it.
func (f *family) keepBridge() {
	runtime.LockOSThread() // never unlocked, see launch
	data, err := folders.Data()
	if err != nil {
		f.log.Error("the remote will not work", "error", err)
		return
	}
	delay := bridgeFirst
	for {
		began := time.Now()
		if bridgestate.Held(bridgestate.Instance) {
			// Started by hand, or of another session of this account.
			time.Sleep(bridgeLast)
			continue
		}
		cmd := exec.Command(f.bridge, "--log-dir", filepath.Join(data, "TiviLauncher", "logs"))
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
		version, _ := os.Stat(f.bridge)
		if err := f.start(cmd); errors.Is(err, errEnding) {
			return
		} else if err != nil {
			f.log.Error("the bridge did not start", "error", err)
		} else if f.watchBridge(cmd, version) {
			delay = bridgeFirst
			continue
		}
		if time.Since(began) >= bridgeSteady {
			delay = bridgeFirst
		}
		time.Sleep(delay)
		delay = min(2*delay, bridgeLast)
	}
}

// repeatKeys sets the repeat of the keys: X11 makes its own, and gives each new keyboard
// the usual one. The bridge has a new one each time it starts.
func (f *family) repeatKeys() {
	for ready, first := false, true; ; time.Sleep(repeatInterval) {
		was := ready
		ready = bridgestate.Held(bridgestate.Ready)
		if !first && (was || !ready) {
			continue
		}
		first = false
		time.Sleep(repeatMargin)
		cmd := exec.Command("xset", keyRepeat...)
		if err := f.start(cmd); err != nil {
			f.log.Warn("the repeat of the keys stays as it is", "error", err)
			continue
		}
		if code, err := f.wait(cmd); code != 0 || err != nil {
			f.log.Warn("the repeat of the keys stays as it is", "exitCode", code, "error", err)
		}
	}
}

// keepFocus gives the keyboard back to the launcher when the window that had it is gone,
// the settings or a question of polkit for example. Openbox gives it to nobody then: it
// leaves out the windows that are in no taskbar. The remote would have no effect.
func (f *family) keepFocus() {
	for lost := false; ; time.Sleep(focusInterval) {
		c, err := x11.Shared()
		if err != nil {
			continue
		}
		windows := c.Stacked()
		was := lost
		if lost = !slices.Contains(windows, c.Active()); !lost || !was {
			continue // the next window may be about to get it
		}
		for _, w := range windows {
			if !slices.Contains(c.Class(w), programs.Launcher) || c.Iconic(w) {
				continue
			}
			if err := c.Activate(w); err != nil {
				f.log.Warn("the launcher has not got the keyboard back", "error", err)
			}
			break
		}
	}
}

// watchBridge returns when the bridge has stopped, true if that was for a new version.
func (f *family) watchBridge(cmd *exec.Cmd, version os.FileInfo) bool {
	ended := make(chan int, 1)
	go func() {
		code, _ := f.wait(cmd)
		ended <- code
	}()
	for {
		select {
		case code := <-ended:
			f.log.Warn("the bridge stopped", "exitCode", code)
			return false
		case <-f.renew:
		}
		if now, err := os.Stat(f.bridge); err != nil || version == nil || os.SameFile(now, version) {
			continue
		}
		f.log.Info("the bridge was updated, starting it again")
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-ended:
		case <-time.After(endTimeout):
			_ = cmd.Process.Kill()
			<-ended
		}
		return true
	}
}

// reap buries the processes whose parent has ended, which become children of this one.
func (f *family) reap() {
	died := make(chan os.Signal, 1)
	signal.Notify(died, syscall.SIGCHLD)
	for {
		select {
		case <-died:
		case <-time.After(orphanInterval):
		}
		f.mu.Lock()
		for _, p := range processes() {
			if p.parent == os.Getpid() && p.dead && !f.mine[p.pid] {
				_, _ = syscall.Wait4(p.pid, nil, syscall.WNOHANG, nil)
			}
		}
		f.mu.Unlock()
	}
}

// end stops all the programs of the session, and starts no other.
func (f *family) end() {
	f.once.Do(func() {
		f.mu.Lock()
		f.ended = true
		f.mu.Unlock()
		signalAll(syscall.SIGTERM)
		for deadline := time.Now().Add(endTimeout); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			if len(descendants(processes(), os.Getpid())) == 0 {
				return
			}
		}
		// One may start another meanwhile.
		for range 3 {
			signalAll(syscall.SIGKILL)
			time.Sleep(50 * time.Millisecond)
		}
	})
}

func signalAll(s syscall.Signal) {
	for _, pid := range descendants(processes(), os.Getpid()) {
		_ = syscall.Kill(pid, s)
	}
}

type process struct {
	pid, parent int
	dead        bool // but not buried
}

func processes() []process {
	files, _ := filepath.Glob("/proc/[0-9]*/stat")
	var all []process
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue // ended meanwhile
		}
		if p, ok := parseStat(string(data)); ok {
			all = append(all, p)
		}
	}
	return all
}

// parseStat reads "pid (name) state parent ...", where the name may hold anything.
func parseStat(line string) (process, bool) {
	number, _, _ := strings.Cut(line, " ")
	pid, err := strconv.Atoi(number)
	fields := strings.Fields(line[strings.LastIndexByte(line, ')')+1:])
	if err != nil || len(fields) < 2 {
		return process{}, false
	}
	parent, err := strconv.Atoi(fields[1])
	return process{pid, parent, fields[0] == "Z" || fields[0] == "X"}, err == nil
}

// descendants are those that still run.
func descendants(all []process, of int) []int {
	var alive []int
	parents := []int{of}
	for len(parents) > 0 {
		var next []int
		for _, p := range all {
			if slices.Contains(parents, p.parent) {
				next = append(next, p.pid)
				if !p.dead {
					alive = append(alive, p.pid)
				}
			}
		}
		parents = next
	}
	return alive
}
