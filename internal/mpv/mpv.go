// Package mpv runs mpv, which reads the videos, and speaks to it: JSON over a named pipe
// on Windows, a socket on Linux, see https://mpv.io/manual/stable/#json-ipc.
package mpv

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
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

// invalidParameter is how mpv refuses an order that it reads otherwise.
const invalidParameter = "invalid parameter"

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

type answer struct {
	err  string // "success" without one
	data json.RawMessage
}

// listen gives the events of an mpv that has been joined to told.
func (p *Process) listen(told func(Event)) {
	go p.read()
	go func() {
		for event := range p.events {
			told(event)
		}
	}()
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
		if errors.Is(err, os.ErrClosed) || errors.Is(err, io.ErrClosedPipe) || broken(err) {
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
	options := map[string]string{
		"demuxer": demuxerOf(path), "start": fmt.Sprintf("%.3f", start), "pause": "no",
		"aid": "auto", "sid": sid, "audio-delay": "0", "sub-delay": "0",
	}
	data, err := p.Command("loadfile", path, "replace", -1, options)
	if err != nil && strings.HasSuffix(err.Error(), invalidParameter) {
		// Before 0.38, as on Ubuntu 24.04, there is no place in the list to give.
		data, err = p.Command("loadfile", path, "replace", options)
	}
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
