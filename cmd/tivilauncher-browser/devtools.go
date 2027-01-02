package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// world is the name of the place where our script runs in a page, out of its reach.
const world = "tivilauncher"

const answerTime = 3 * time.Second

var errSlow = errors.New("the page does not answer")

// frame is a page, or one within another. Those of other sites run in another process,
// which has a session of its own.
type frame struct {
	id, session string
	context     int64
}

// devtools runs our script in pages, through the DevTools protocol of the browser.
type devtools struct {
	script string
	// send calls the browser on its thread.
	send func(session, method, params string, done func(result string, err error))
	// sessions of the frames in other processes, by frame.
	sessions map[string]string
}

func newDevtools(script string, send func(session, method, params string, done func(string, error))) *devtools {
	return &devtools{script: "if (!globalThis.tv) {\n" + script + "\n}\nvoid 0", send: send, sessions: make(map[string]string)}
}

type params map[string]any

func (d *devtools) call(session, method string, p params, out any) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	type answer struct {
		result string
		err    error
	}
	got := make(chan answer, 1)
	d.send(session, method, string(data), func(result string, err error) { got <- answer{result, err} })
	select {
	case a := <-got:
		if a.err != nil {
			return fmt.Errorf("%s: %w %s", method, a.err, a.result)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal([]byte(a.result), out)
	case <-time.After(answerTime):
		return fmt.Errorf("%s: %w", method, errSlow)
	}
}

// input sends what the user does without waiting for the page, which may ask something
// with a dialog before it answers.
func (d *devtools) input(session, method string, p params) error {
	return d.inputThen(session, method, p, func() {})
}

// inputThen calls done, from any goroutine, once the page has handled it.
func (d *devtools) inputThen(session, method string, p params, done func()) error {
	data, err := json.Marshal(p)
	if err == nil {
		d.send(session, method, string(data), func(string, error) { done() })
	}
	return err
}

// main finds the page itself.
func (d *devtools) main() (*frame, error) {
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID string `json:"id"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if err := d.call("", "Page.getFrameTree", params{}, &tree); err != nil {
		return nil, err
	}
	return &frame{id: tree.FrameTree.Frame.ID}, nil
}

// all finds the page and every frame in it, at any depth. Those of a same site run in the
// process of the page, and the others have a session.
func (d *devtools) all() (frames []*frame, err error) {
	type tree struct {
		Frame struct {
			ID string `json:"id"`
		} `json:"frame"`
		Children []tree `json:"childFrames"`
	}
	var add func(session string, t tree)
	add = func(session string, t tree) {
		frames = append(frames, &frame{id: t.Frame.ID, session: session})
		for _, child := range t.Children {
			if d.sessions[child.Frame.ID] == "" {
				add(session, child)
			}
		}
	}
	var errs []error
	for _, session := range append([]string{""}, slices.Collect(maps.Values(d.sessions))...) {
		var got struct {
			FrameTree tree `json:"frameTree"`
		}
		if err := d.call(session, "Page.getFrameTree", params{}, &got); err != nil {
			errs = append(errs, err)
			continue
		}
		add(session, got.FrameTree)
	}
	return frames, errors.Join(errs...)
}

// enter puts our script in a frame, once.
func (d *devtools) enter(f *frame) error {
	var made struct {
		ID int64 `json:"executionContextId"`
	}
	if err := d.call(f.session, "Page.createIsolatedWorld", params{"frameId": f.id, "worldName": world}, &made); err != nil {
		return err
	}
	f.context = made.ID
	_, err := d.evaluate(f, d.script, true)
	return err
}

type evaluated struct {
	Value    json.RawMessage `json:"value"`
	ObjectID string          `json:"objectId"`
}

func (d *devtools) evaluate(f *frame, expression string, byValue bool) (evaluated, error) {
	var got struct {
		Result    evaluated `json:"result"`
		Exception *struct {
			Text      string `json:"text"`
			Exception struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	// As if the user had just pressed something in the page, which is the case.
	err := d.call(f.session, "Runtime.evaluate", params{
		"expression": expression, "contextId": f.context, "returnByValue": byValue, "userGesture": true,
	}, &got)
	if err == nil && got.Exception != nil {
		err = errors.New(got.Exception.Text + " " + got.Exception.Exception.Description)
	}
	return got.Result, err
}

// run evaluates something with our script, which it puts there first if the page is a
// new one.
func (d *devtools) run(f *frame, expression string, byValue bool) (evaluated, error) {
	if f.context != 0 {
		got, err := d.evaluate(f, expression, byValue)
		// The page has changed.
		if err == nil || errors.Is(err, errSlow) || !strings.Contains(err.Error(), "ontext") {
			return got, err
		}
	}
	if err := d.enter(f); err != nil {
		return evaluated{}, err
	}
	return d.evaluate(f, expression, byValue)
}

// ask evaluates something and reads its answer, if out is not nil.
func (d *devtools) ask(f *frame, expression string, out any) error {
	got, err := d.run(f, expression, true)
	if err != nil || out == nil || len(got.Value) == 0 {
		return err
	}
	return json.Unmarshal(got.Value, out)
}

// offered finds the frame that our script points at.
func (d *devtools) offered(parent *frame) (*frame, error) {
	element, err := d.run(parent, "tv.frame()", false)
	if err != nil {
		return nil, err
	}
	var node struct {
		Node struct {
			FrameID string `json:"frameId"`
		} `json:"node"`
	}
	if err := d.call(parent.session, "DOM.describeNode", params{"objectId": element.ObjectID}, &node); err != nil {
		return nil, err
	}
	if node.Node.FrameID == "" {
		return nil, errors.New("no page in the frame")
	}
	f := &frame{id: node.Node.FrameID, session: parent.session}
	if session, found := d.sessions[f.id]; found {
		f.session = session
	}
	return f, nil
}

// prepare sets a session up: the frames in it get theirs, and pages never notice that
// the keyboard is ours.
func (d *devtools) prepare(session string) error {
	return errors.Join(
		d.call(session, "Target.setAutoAttach", params{
			"autoAttach": true, "waitForDebuggerOnStart": false, "flatten": true, "filter": []params{{"type": "iframe"}},
		}, nil),
		d.call(session, "Emulation.setFocusEmulationEnabled", params{"enabled": true}, nil),
		// Of no use without a mouse, and they take room.
		d.call(session, "Emulation.setScrollbarsHidden", params{"hidden": true}, nil),
		// Nobody can choose a file with a remote.
		d.call(session, "Page.setInterceptFileChooserDialog", params{"enabled": true}, nil),
	)
}

// attached and detached follow the frames of other processes.
func (d *devtools) attached(event string) error {
	var e struct {
		SessionID string `json:"sessionId"`
		Target    struct {
			ID   string `json:"targetId"`
			Type string `json:"type"`
		} `json:"targetInfo"`
	}
	if err := json.Unmarshal([]byte(event), &e); err != nil || e.Target.Type != "iframe" {
		return err
	}
	d.sessions[e.Target.ID] = e.SessionID
	return d.prepare(e.SessionID)
}

func (d *devtools) detached(event string) {
	var e struct {
		SessionID string `json:"sessionId"`
	}
	if json.Unmarshal([]byte(event), &e) != nil {
		return
	}
	for id, session := range d.sessions {
		if session == e.SessionID {
			delete(d.sessions, id)
		}
	}
}

// mouse acts as the real one, on the whole page. zoom turns the places that pages know
// into those of the window.
func (d *devtools) mouse(kind string, x, y, zoom float64, more params) error {
	p := params{"type": kind, "x": x * zoom, "y": y * zoom}
	for name, value := range more {
		p[name] = value
	}
	return d.call("", "Input.dispatchMouseEvent", p, nil)
}

// click calls done once the page has handled it.
func (d *devtools) click(x, y, zoom float64, done func()) error {
	press := func(kind string, done func()) error {
		return d.inputThen("", "Input.dispatchMouseEvent", params{"type": kind, "x": x * zoom, "y": y * zoom, "button": "left", "clickCount": 1}, done)
	}
	return errors.Join(d.mouse("mouseMoved", x, y, zoom, nil), press("mousePressed", func() {}), press("mouseReleased", done))
}

// submit presses Enter in the field that has the focus.
func (d *devtools) submit(session string) error {
	down := params{"type": "keyDown", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13, "text": "\r"}
	up := params{"type": "keyUp", "key": "Enter", "code": "Enter", "windowsVirtualKeyCode": 13}
	return errors.Join(d.input(session, "Input.dispatchKeyEvent", down), d.input(session, "Input.dispatchKeyEvent", up))
}
