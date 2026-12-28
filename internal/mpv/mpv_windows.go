package mpv

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Process is an mpv that runs. It ends with this program, however that one ends.
type Process struct {
	cmd    *exec.Cmd
	job    windows.Handle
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
		"--wid=" + strconv.FormatUint(uint64(window), 10), "--focus-on=never", "--load-console=no", "--load-select=no",
		"--load-positioning=no", "--load-commands=no", "--input-builtin-dragging=no",
		// "composition" shows nothing in the window of another program.
		"--gpu-api=d3d11", "--d3d11-output-mode=window",
	}
}

// broken is what writing to an mpv that has ended gives, besides the usual errors.
func broken(error) bool { return false }

// Start runs the program exe, which draws in a window. told gets the events, one at a
// time, on a goroutine of its own: it may give orders. extra are more options.
func Start(exe string, window uintptr, told func(Event), extra ...string) (*Process, error) {
	name := `\\.\pipe\tivilauncher-video-` + rand.Text() // for no other program to be there first
	p := &Process{
		cmd:    exec.Command(exe, append(args(name, system(window)), extra...)...),
		events: make(chan Event, 256), done: make(chan struct{}), waiting: make(map[int]chan answer),
	}
	p.cmd.Dir = filepath.Dir(exe)
	var err error
	if p.job, err = newJob(); err != nil {
		return nil, err
	}
	if err := p.cmd.Start(); err != nil {
		_ = windows.CloseHandle(p.job)
		return nil, fmt.Errorf("start mpv: %w", err)
	}
	go func() {
		_ = p.cmd.Wait()
		close(p.done)
		_ = windows.CloseHandle(p.job)
	}()
	if err = p.join(); err == nil {
		p.pipe, err = p.connect(name)
	}
	if err != nil {
		_ = p.cmd.Process.Kill()
		return nil, err
	}
	p.listen(told)
	return p, nil
}

func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}
	return job, nil
}

func (p *Process) join() error {
	var failed error
	err := p.cmd.Process.WithHandle(func(handle uintptr) {
		failed = windows.AssignProcessToJobObject(p.job, windows.Handle(handle))
	})
	return errors.Join(err, failed)
}

// connect waits for the pipe, which mpv opens a moment after it starts.
func (p *Process) connect(name string) (*os.File, error) {
	wide, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	for deadline := time.Now().Add(startTime); ; {
		// Overlapped, or nothing could be written while waiting for something to read.
		handle, err := windows.CreateFile(wide, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
			windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
		if err == nil {
			return os.NewFile(uintptr(handle), "mpv"), nil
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
