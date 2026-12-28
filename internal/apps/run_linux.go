package apps

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Each application runs under a keeper, which is this very program started again under
// another name. All that the application starts stays below the keeper, even what leaves
// its group or its session: the kernel gives it the orphans. So the keeper knows what to
// end, and ends it too when the launcher goes away, whatever the reason: it then reads
// the end of their socket. It is what the job is on Windows.

// keeperName is the name that the keeper is started under.
const keeperName = "tivilauncher-keeper"

// Messages on the socket, of one byte.
const (
	started = 's' // keeper: the application runs
	failed  = 'f' // keeper: it does not, and why
	exited  = 'x' // keeper: it has exited, but maybe not what it started
	kill    = 'k' // launcher: end all of it
	detach  = 'd' // launcher: let it outlive me
)

const (
	keeperSocket = 3 // the first file after the standard ones
	startTimeout = 15 * time.Second
	killWait     = 500 * time.Millisecond
	killPause    = 5 * time.Millisecond
)

func pause() { time.Sleep(killPause) }

// Before any main: every program that opens applications can then be a keeper.
func init() {
	if len(os.Args) > 1 && os.Args[0] == keeperName {
		keep(os.Args[1], os.Args[1:])
	}
}

// keptProcess is an application under its keeper.
type keptProcess struct {
	keeper int // its process
	socket *os.File
	over   atomic.Bool   // the application exited
	done   chan struct{} // closed when nothing of it runs any more
}

// startKept runs a program under a keeper. With detached, it outlives this one.
func startKept(path string, args []string, detached bool) (*keptProcess, error) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("socketpair: %w", err)
	}
	_ = unix.SetNonblock(pair[0], true) // for the deadline
	ours, theirs := os.NewFile(uintptr(pair[0]), "keeper"), os.NewFile(uintptr(pair[1]), "launcher")
	defer theirs.Close()
	command := exec.Command("/proc/self/exe")
	command.Args = append([]string{keeperName, path}, args...)
	command.ExtraFiles = []*os.File{theirs}
	// The folder of the program is not one to write in, unlike on Windows.
	if command.Dir, err = os.UserHomeDir(); err != nil || !isDirectory(command.Dir) {
		command.Dir = "/"
	}
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		_ = ours.Close()
		return nil, fmt.Errorf("start the keeper: %w", err)
	}
	go func() { _ = command.Wait() }()

	p := &keptProcess{keeper: command.Process.Pid, socket: ours, done: make(chan struct{})}
	if detached {
		p.tell(detach)
	}
	_ = ours.SetReadDeadline(time.Now().Add(startTimeout))
	answer := make([]byte, 1)
	if _, err = io.ReadFull(ours, answer); err == nil && answer[0] == failed {
		why, _ := io.ReadAll(ours)
		err = errors.New(string(why))
	}
	if err != nil {
		_ = ours.Close()
		return nil, fmt.Errorf("start %s: %w", path, err)
	}
	_ = ours.SetReadDeadline(time.Time{})
	go p.follow()
	return p, nil
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func (p *keptProcess) follow() {
	defer close(p.done)
	defer p.over.Store(true)
	message := make([]byte, 1)
	for {
		if _, err := io.ReadFull(p.socket, message); err != nil {
			_ = p.socket.Close()
			return // the keeper has nothing left to keep
		}
		if message[0] == exited {
			p.over.Store(true)
		}
	}
}

func (p *keptProcess) tell(message byte) { _, _ = p.socket.Write([]byte{message}) }

func (p *keptProcess) exited() bool { return p.over.Load() }

func (p *keptProcess) kill() {
	p.tell(kill)
	select {
	case <-p.done:
	case <-time.After(killWait):
	}
}

// release has nothing to free: the keeper goes on until all has exited.
func (p *keptProcess) release() {}

func (p *keptProcess) running() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

// keep is the whole life of a keeper.
func keep(path string, args []string) {
	syscall.CloseOnExec(keeperSocket)
	socket := os.NewFile(keeperSocket, "launcher")
	say := func(message string) { _, _ = io.WriteString(socket, message) }
	fail := func(err error) {
		say(string(rune(failed)) + err.Error())
		os.Exit(1)
	}
	// Orphans come to this process, instead of the first one.
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		fail(fmt.Errorf("PR_SET_CHILD_SUBREAPER: %w", err))
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, unix.SIGTERM, unix.SIGINT, unix.SIGHUP)

	nowhere, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		fail(err)
	}
	child, err := syscall.ForkExec(path, args, &syscall.ProcAttr{
		Env:   os.Environ(),
		Files: []uintptr{nowhere.Fd(), nowhere.Fd(), nowhere.Fd()},
		Sys:   &syscall.SysProcAttr{Setpgid: true},
	})
	if err != nil {
		fail(err)
	}
	say(string(rune(started)))

	end := sync.OnceFunc(func() {
		killUnder(info{pid: os.Getpid()}, false)
		os.Exit(0)
	})
	go func() {
		<-signals
		end()
	}()
	go func() {
		message, detached := make([]byte, 1), false
		for {
			if _, err := io.ReadFull(socket, message); err != nil {
				if !detached {
					end() // the launcher is gone
				}
				return
			}
			switch message[0] {
			case kill:
				end()
			case detach:
				detached = true
			}
		}
	}()
	for {
		pid, err := syscall.Wait4(-1, nil, 0, nil)
		switch {
		case errors.Is(err, syscall.EINTR):
		case err != nil:
			os.Exit(0) // nothing is left
		case pid == child:
			say(string(rune(exited)))
		}
	}
}
