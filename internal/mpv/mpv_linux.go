package mpv

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Process is an mpv that runs. It ends with this program, however that one ends.
type Process struct {
	cmd    *exec.Cmd
	pipe   io.ReadWriteCloser
	events chan Event
	done   chan struct{}

	mu      sync.Mutex
	last    int
	waiting map[int]chan answer
}

// system are the options of mpv for this system.
func system(window uintptr) []string {
	return []string{
		"--wid=" + strconv.FormatUint(uint64(window), 10),
		// Without acceleration, as in a virtual machine, mpv draws by itself.
		"--vo=gpu-next,gpu,x11",
		// Those of the releases differ: see known.
		"--focus-on=never", "--focus-on-open=no", "--load-console=no", "--load-osd-console=no", "--load-select=no",
		"--load-positioning=no", "--load-commands=no", "--input-builtin-dragging=no",
	}
}

// optional are the options that some releases of mpv lack, and that only concern
// its looks: Ubuntu has 0.37, and an unknown option stops mpv at once. None of
// those that keep mpv away from the network is here: without one of them, it must
// not start.
var optional = []string{
	"focus-on", "focus-on-open", "load-console", "load-osd-console", "load-select", "load-positioning",
	"load-commands", "input-builtin-dragging", "input-builtin-drag-and-drop", "media-controls",
}

// known leaves out the optional options that the list of this mpv does not have.
func known(options []string, list string) []string {
	has := map[string]bool{}
	for _, field := range strings.Fields(list) {
		if name, ok := strings.CutPrefix(field, "--"); ok {
			has[name] = true
		}
	}
	return slices.DeleteFunc(options, func(option string) bool {
		name, _, _ := strings.Cut(strings.TrimPrefix(option, "--"), "=")
		name = strings.TrimPrefix(name, "no-")
		return slices.Contains(optional, name) && !has[name]
	})
}

// runtimeFolder is where the socket is: of this user alone, and empty after a restart.
func runtimeFolder() (string, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if !filepath.IsAbs(base) {
		return "", errors.New("mpv: XDG_RUNTIME_DIR is not set")
	}
	dir := filepath.Join(base, "tivilauncher")
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("mpv: %s is not a folder", dir)
	}
	return dir, os.Chmod(dir, 0o700) // which fails on the folder of another user
}

// environment is that of the player, without what would take mpv elsewhere: to the
// settings of the user, or to a Wayland server that knows nothing of our window.
func environment() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return name == "MPV_HOME" || name == "WAYLAND_DISPLAY"
	})
}

// broken is what writing to an mpv that has ended gives, besides the usual errors.
func broken(err error) bool { return errors.Is(err, syscall.EPIPE) || errors.Is(err, net.ErrClosed) }

// Start runs the program exe, which draws in a window. told gets the events, one at a
// time, on a goroutine of its own: it may give orders. extra are more options.
func Start(exe string, window uintptr, told func(Event), extra ...string) (*Process, error) {
	folder, err := runtimeFolder()
	if err != nil {
		return nil, err
	}
	list := exec.Command(exe, "--no-config", "--list-options")
	list.Env = environment()
	options, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("start mpv: %w", err)
	}
	name := filepath.Join(folder, "mpv-"+rand.Text()+".sock")
	p := &Process{
		cmd:    exec.Command(exe, known(append(args(name, system(window)), extra...), string(options))...),
		events: make(chan Event, 256), done: make(chan struct{}), waiting: make(map[int]chan answer),
	}
	p.cmd.Env = environment()
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := p.run(name); err != nil {
		return nil, fmt.Errorf("start mpv: %w", err)
	}
	if p.pipe, err = p.connect(name); err != nil {
		_ = p.cmd.Process.Kill()
		return nil, err
	}
	p.listen(told)
	return p, nil
}

// run starts mpv and waits for it on a thread of its own: Linux kills the child when
// the thread that started it ends, even while the program goes on.
func (p *Process) run(socket string) error {
	started := make(chan error)
	go func() {
		runtime.LockOSThread()
		err := p.cmd.Start()
		started <- err
		if err == nil {
			_ = p.cmd.Wait()
			_ = os.Remove(socket)
			close(p.done)
		}
	}()
	return <-started
}

// connect waits for the socket, which mpv opens a moment after it starts.
func (p *Process) connect(name string) (net.Conn, error) {
	for deadline := time.Now().Add(startTime); ; {
		conn, err := net.Dial("unix", name)
		if err == nil {
			return conn, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("connect to mpv: %w", err)
		}
		select {
		case <-p.done:
			return nil, ErrGone
		case <-time.After(connectPoll):
		}
	}
}
