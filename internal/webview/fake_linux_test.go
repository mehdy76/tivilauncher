package webview

import (
	"bufio"
	"encoding/json"
	"io"
	"slices"
	"sync"
	"testing"
	"time"
)

const (
	pageFrame    = "FRAME"
	guardSession = "GUARD"
	pageSession  = "PAGE"
)

// fake stands for a browser at the other end of the pipes.
type fake struct {
	out io.Writer

	mu      sync.Mutex
	asked   []message
	answers map[string]func(message) any
	history history
	attach  []string
	changed chan struct{}
}

func newFake(in io.Reader, out io.Writer) *fake {
	f := &fake{out: out, answers: make(map[string]func(message) any), changed: make(chan struct{}, 1), attach: []string{guardSession, pageSession},
		history: history{Entries: []entry{{ID: 1, URL: firstPage}}}}
	go func() {
		for reader := bufio.NewReader(in); ; {
			data, err := reader.ReadBytes(0)
			if err != nil {
				return
			}
			var m message
			if json.Unmarshal(data[:len(data)-1], &m) == nil {
				f.receive(m)
			}
		}
	}()
	return f
}

func (f *fake) receive(m message) {
	f.mu.Lock()
	f.asked = append(f.asked, m)
	answer := f.answers[m.Method]
	var result any = params{}
	switch {
	case answer != nil:
		f.mu.Unlock()
		result = answer(m)
		f.mu.Lock()
	case m.Method == "Target.getTargets":
		result = params{"targetInfos": []params{{"targetId": "x", "type": "browser"}, {"targetId": "page", "type": "page", "url": firstPage}}}
	case m.Method == "Target.attachToTarget":
		session := f.attach[0]
		result, f.attach = params{"sessionId": session}, f.attach[1:]
		// Chrome tells of our own sessions as well.
		f.mu.Unlock()
		f.tell("", "Target.attachedToTarget", params{"sessionId": session, "targetInfo": params{"type": "page", "targetId": "page"}})
		f.mu.Lock()
	case m.Method == "Page.getFrameTree":
		result = params{"frameTree": params{"frame": params{"id": pageFrame}}}
	case m.Method == "Page.getNavigationHistory":
		result = f.history
	}
	f.mu.Unlock()
	if text, ok := result.(error); ok {
		f.write(params{"id": m.ID, "sessionId": m.Session, "error": params{"code": -32000, "message": text.Error()}})
	} else {
		f.write(params{"id": m.ID, "sessionId": m.Session, "result": result})
	}
	select {
	case f.changed <- struct{}{}:
	default:
	}
}

func (f *fake) write(v any) {
	data, _ := json.Marshal(v)
	f.mu.Lock()
	defer f.mu.Unlock()
	_, _ = f.out.Write(append(data, 0))
}

func (f *fake) tell(session, method string, p params) {
	f.write(params{"sessionId": session, "method": method, "params": p})
}

func (f *fake) all(method string) (list []message) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.asked {
		if m.Method == method {
			list = append(list, m)
		}
	}
	return list
}

func (m message) get(name string) any {
	var all map[string]any
	_ = json.Unmarshal(m.Params, &all)
	return all[name]
}

// wait returns the n-th message with this method, from 1.
func (f *fake) wait(t *testing.T, method string, n int) message {
	t.Helper()
	for deadline := time.After(5 * time.Second); ; {
		if list := f.all(method); len(list) >= n {
			return list[n-1]
		}
		select {
		case <-f.changed:
		case <-time.After(20 * time.Millisecond):
		case <-deadline:
			t.Fatalf("%s was asked %d times instead of %d", method, len(f.all(method)), n)
		}
	}
}

// joined returns a view of a fake browser, ready.
func joined(t *testing.T, o Options) (*View, *fake, io.Closer) {
	t.Helper()
	theirIn, ourOut := io.Pipe()
	ourIn, theirOut := io.Pipe()
	f := newFake(theirIn, theirOut)
	v := &View{}
	v.join(ourIn, ourOut, o)
	t.Cleanup(func() { v.Close(); _ = theirOut.Close(); <-v.peer.done })
	if err := v.prepare(); err != nil {
		t.Fatal(err)
	}
	return v, f, theirOut
}

func indexOf(list []message, method string) int {
	return slices.IndexFunc(list, func(m message) bool { return m.Method == method })
}
