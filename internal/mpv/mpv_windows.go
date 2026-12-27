// Package mpv runs mpv, which reads the videos, and speaks to it: JSON over a named pipe,
// see https://mpv.io/manual/stable/#json-ipc.
package mpv

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// startTime is long: an antivirus may read the whole program first.
	startTime   = 20 * time.Second
	answerTime  = 5 * time.Second
	quitTime    = 2 * time.Second
	connectPoll = 20 * time.Millisecond
	// longestLine is more than the list of the tracks of any file.
	longestLine = 8 << 20
)

// ErrGone is the answer of an mpv that has ended.
var ErrGone = errors.New("mpv has ended")

// Event is what mpv tells by itself.
type Event struct {
	Event  string          `json:"event"` // "property-change", "end-file"...
	Name   string          `json:"name"`  // of the property
	Data   json.RawMessage `json:"data"`  // its value, absent while it has none
	Reason string          `json:"reason"`
	Entry  int             `json:"playlist_entry_id"`
}

// Process is an mpv that runs. It ends with this program, however that one ends.
type Process struct {
	cmd    *exec.Cmd
	job    windows.Handle
	pipe   *os.File
	events chan Event
	done   chan struct{}

	mu      sync.Mutex
	last    int
	waiting map[int]chan answer
}

type answer struct {
	err  string // "success" without one
	data json.RawMessage
}

// Start runs the program exe, which draws in a window. told gets the events, one at a
// time, on a goroutine of its own: it may give orders. extra are more options.
func Start(exe string, window uintptr, told func(Event), extra ...string) (*Process, error) {
	name := `\\.\pipe\tivilauncher-video-` + rand.Text() // for no other program to be there first
	p := &Process{
		cmd:    exec.Command(exe, append(args(name, window), extra...)...),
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
	go p.read()
	go func() {
		for event := range p.events {
			told(event)
		}
	}()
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

// read gives the answers and the events away until mpv ends.
func (p *Process) read() {
	defer close(p.events)
	lines := bufio.NewScanner(p.pipe)
	lines.Buffer(nil, longestLine)
	for lines.Scan() {
		p.receive(lines.Bytes())
	}
	// Without its pipe, it could not be told to stop.
	_ = p.cmd.Process.Kill()
	_ = p.pipe.Close()
}

func (p *Process) receive(line []byte) {
	var message struct {
		Event
		Error   string `json:"error"`
		Request int    `json:"request_id"`
	}
	line = bytes.ToValidUTF8(line, []byte("\uFFFD")) // titles come as they are in the file
	if json.Unmarshal(line, &message) != nil {
		return
	}
	if message.Event.Event != "" {
		p.events <- message.Event
		return
	}
	p.mu.Lock()
	waiting := p.waiting[message.Request]
	delete(p.waiting, message.Request)
	p.mu.Unlock()
	if waiting != nil {
		waiting <- answer{message.Error, message.Data}
	}
}

// Done is closed once mpv has ended.
func (p *Process) Done() <-chan struct{} { return p.done }

// Command gives an order and returns what mpv answers.
func (p *Process) Command(words ...any) (json.RawMessage, error) {
	got := make(chan answer, 1)
	p.mu.Lock()
	p.last++
	id := p.last
	p.waiting[id] = got
	line, err := json.Marshal(map[string]any{"command": words, "request_id": id})
	if err == nil {
		_, err = p.pipe.Write(append(line, '\n'))
	}
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		delete(p.waiting, id)
		p.mu.Unlock()
	}()
	if err != nil {
		if errors.Is(err, os.ErrClosed) || errors.Is(err, io.ErrClosedPipe) {
			return nil, ErrGone
		}
		return nil, err
	}
	select {
	case a := <-got:
		if a.err != "success" {
			return nil, fmt.Errorf("mpv: %v: %s", words[0], a.err) // the others may name a file
		}
		return a.data, nil
	case <-p.done:
		return nil, ErrGone
	case <-time.After(answerTime):
		return nil, fmt.Errorf("mpv: %v: no answer", words[0])
	}
}

// Set changes a property.
func (p *Process) Set(name string, value any) error {
	_, err := p.Command("set_property", name, value)
	return err
}

// Get reads a property into value.
func (p *Process) Get(name string, value any) error {
	data, err := p.Command("get_property", name)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

// Observe asks for an event now, and whenever one of these properties changes.
func (p *Process) Observe(names ...string) error {
	for i, name := range names {
		if _, err := p.Command("observe_property", i+1, name); err != nil {
			return err
		}
	}
	return nil
}

// Open plays a file from a place, in seconds, instead of what plays, with subtitles if
// there are some to choose. It returns the number that the events about it have.
func (p *Process) Open(path string, start float64, subtitles bool) (entry int, err error) {
	sid := "no"
	if subtitles {
		sid = "auto"
	}
	data, err := p.Command("loadfile", path, "replace", -1, map[string]string{
		"demuxer": demuxerOf(path), "start": fmt.Sprintf("%.3f", start), "pause": "no",
		"aid": "auto", "sid": sid, "audio-delay": "0", "sub-delay": "0",
	})
	if err != nil {
		return 0, err
	}
	var loaded struct {
		Entry int `json:"playlist_entry_id"`
	}
	err = json.Unmarshal(data, &loaded)
	return loaded.Entry, err
}

// demuxerOf chooses between the two readers that open nothing but the file: left to
// itself, mpv also knows several kinds of lists. Its own one is better for Matroska.
func demuxerOf(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return "lavf" // which will say so
	}
	defer file.Close()
	head := make([]byte, 4)
	if _, err := io.ReadFull(file, head); err == nil && bytes.Equal(head, []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		return "mkv"
	}
	return "lavf"
}

// Close ends mpv, by force if it does not do it.
func (p *Process) Close() {
	go func() { _, _ = p.Command("quit") }() // which may not come back
	select {
	case <-p.done:
	case <-time.After(quitTime):
		_ = p.cmd.Process.Kill()
	}
}
