package webview

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// errGone is the answer of a browser that has ended.
var errGone = errors.New("the browser has ended")

// answerTime is how long the browser has to answer while it starts.
const answerTime = 20 * time.Second

type params map[string]any

// message is one of the DevTools protocol, either way.
type message struct {
	ID      int             `json:"id,omitempty"`
	Session string          `json:"sessionId,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// peer speaks to the browser over its two pipes: messages of JSON, each ended by a zero.
type peer struct {
	out  *line[[]byte]
	work *line[func()] // events and answers, one after the other
	done chan struct{} // closed when the browser has ended

	mu      sync.Mutex
	last    int
	closed  bool
	waiting map[int]func(json.RawMessage, error)
}

// newPeer reads until the pipe ends. happened gets the events, then ended is called.
func newPeer(in io.Reader, out io.WriteCloser, happened func(message), ended func()) *peer {
	p := &peer{out: newLine[[]byte](), work: newLine[func()](), done: make(chan struct{}), waiting: make(map[int]func(json.RawMessage, error))}
	go func() {
		broken := false
		p.out.run(func(data []byte) {
			if !broken {
				_, err := out.Write(data)
				broken = err != nil
			}
		})
		_ = out.Close()
	}()
	go p.work.run(func(f func()) { f() })
	go p.read(in, happened, ended)
	return p
}

func (p *peer) read(in io.Reader, happened func(message), ended func()) {
	for reader := bufio.NewReaderSize(in, 1<<16); ; {
		data, err := reader.ReadBytes(0)
		if err != nil {
			break
		}
		var m message
		if json.Unmarshal(data[:len(data)-1], &m) != nil {
			continue
		}
		if m.ID == 0 {
			p.work.add(func() { happened(m) })
			continue
		}
		p.mu.Lock()
		done := p.waiting[m.ID]
		delete(p.waiting, m.ID)
		p.mu.Unlock()
		if done != nil {
			done(m.answer())
		}
	}
	p.mu.Lock()
	p.closed = true
	left := p.waiting
	p.waiting = nil
	p.mu.Unlock()
	for _, done := range left {
		done(nil, errGone)
	}
	close(p.done)
	p.out.close()
	p.work.add(ended)
	p.work.close()
}

func (m message) answer() (json.RawMessage, error) {
	if m.Error != nil {
		return nil, fmt.Errorf("%s (%d)", m.Error.Message, m.Error.Code)
	}
	return m.Result, nil
}

// send asks something. done, which may be nil, must not wait: it is called by what reads
// the answers.
func (p *peer) send(session, method string, asked any, done func(json.RawMessage, error)) {
	if done == nil {
		done = func(json.RawMessage, error) {}
	}
	data, err := json.Marshal(asked)
	if err != nil {
		done(nil, err)
		return
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		done(nil, errGone)
		return
	}
	p.last++
	m := message{ID: p.last, Session: session, Method: method, Params: data}
	data, err = json.Marshal(m)
	if err == nil {
		p.waiting[m.ID] = done
		p.out.add(append(data, 0)) // still locked, for the numbers to follow each other
	}
	p.mu.Unlock()
	if err != nil {
		done(nil, err)
	}
}

// call asks something and waits for its answer. Never from work.
func (p *peer) call(session, method string, asked, answer any) error {
	type reply struct {
		result json.RawMessage
		err    error
	}
	got := make(chan reply, 1)
	p.send(session, method, asked, func(result json.RawMessage, err error) { got <- reply{result, err} })
	select {
	case r := <-got:
		if r.err != nil {
			return fmt.Errorf("%s: %w", method, r.err)
		}
		if answer == nil {
			return nil
		}
		return json.Unmarshal(r.result, answer)
	case <-time.After(answerTime):
		return fmt.Errorf("%s: no answer from the browser", method)
	}
}
