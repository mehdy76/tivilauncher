package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// What the window over the page shows.
const (
	showNothing  = ""
	showMenu     = "menu"
	showKeyboard = "keyboard"
	showList     = "list"
	showDialog   = "dialog"
	showError    = "error"
	showArticle  = "article"
)

// scene is what the overlay draws. Its texts come from pages: it shows them as such.
type scene struct {
	Show string `json:"show"`
	// Page tells the menu about the page, or who asks with a dialog.
	Page *pageState `json:"page,omitempty"`
	// For the keyboard, a list or a dialog.
	Purpose  string   `json:"purpose,omitempty"` // "address" or "field"; "select" or "sites"
	Label    string   `json:"label,omitempty"`
	Value    string   `json:"value,omitempty"`
	Kind     string   `json:"kind,omitempty"` // of field, of dialog or of error
	Options  []string `json:"options,omitempty"`
	Selected int      `json:"selected,omitempty"`
	Article  *article `json:"article,omitempty"`
	// Bar is shown for a short time, whatever else is.
	Bar bar `json:"bar"`
}

type bar struct {
	Number  int    `json:"number"` // changes each time there is something new
	Host    string `json:"host"`
	Secure  bool   `json:"secure"`
	Loading bool   `json:"loading"`
	// Note is the name of a message of the overlay.
	Note string `json:"note,omitempty"`
	// Video tells where a video is, in seconds.
	Video *video `json:"video,omitempty"`
}

type video struct {
	Playing bool    `json:"playing"`
	Time    float64 `json:"time"`
	Length  float64 `json:"length"`
}

type pageState struct {
	Title    string `json:"title"`
	Host     string `json:"host"`
	Address  string `json:"address"`
	Back     bool   `json:"back"`
	Forward  bool   `json:"forward"`
	Kept     bool   `json:"kept"`
	Pinned   bool   `json:"pinned"`
	Zoom     int    `json:"zoom"`
	Pointer  bool   `json:"pointer"`
	Blocking bool   `json:"blocking"`
	// Blocker is false when the settings turn it off everywhere.
	Blocker bool `json:"blocker"`
}

type article struct {
	Title  string `json:"title"`
	Blocks []struct {
		Kind string `json:"kind"`
		Text string `json:"text"`
	} `json:"blocks"`
}

// key is one pressed while the overlay has the remote.
type key struct {
	Number int    `json:"number"`
	Key    string `json:"key"` // as in a KeyboardEvent, or a character
	Repeat bool   `json:"repeat"`
}

// order is what the user chose in the overlay.
type order struct {
	Do    string `json:"do"`
	Value string `json:"value"`
	Index int    `json:"index"`
}

const (
	longPoll  = 20 * time.Second
	keysKept  = 64
	maxOrder  = 1 << 16
	pathNext  = "/next"
	pathOrder = "/do"
)

// overlay speaks with the page of our own window over the site. Wails serves it to that
// window alone: nothing listens on the network, and pages have no way to it.
type overlay struct {
	files  http.Handler
	orders func(order)

	mu      sync.Mutex
	number  int // of the scene
	scene   scene
	keys    []key
	lastKey int
	device  string        // what was used last: the hints name its buttons
	changed chan struct{} // closed at each change
}

func newOverlay(files http.Handler, orders func(order)) *overlay {
	return &overlay{files: files, orders: orders, changed: make(chan struct{})}
}

func (o *overlay) change(f func()) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f()
	close(o.changed)
	o.changed = make(chan struct{})
}

// set shows something else.
func (o *overlay) set(s scene) { o.change(func() { o.number++; o.scene = s }) }

func (o *overlay) press(name string, repeat bool) {
	o.change(func() {
		o.lastKey++
		o.keys = append(o.keys, key{o.lastKey, name, repeat})
		o.keys = o.keys[max(0, len(o.keys)-keysKept):]
	})
}

// use tells which device is in use.
func (o *overlay) use(device string) {
	o.mu.Lock()
	same := o.device == device
	o.mu.Unlock()
	if !same {
		o.change(func() { o.device = device })
	}
}

func (o *overlay) inUse() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.device
}

func (o *overlay) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case pathNext:
		o.next(w, r)
	case pathOrder:
		var got order
		if r.Method != http.MethodPost || json.NewDecoder(http.MaxBytesReader(w, r.Body, maxOrder)).Decode(&got) != nil {
			http.Error(w, "not an order", http.StatusBadRequest)
			return
		}
		o.orders(got)
		w.WriteHeader(http.StatusNoContent)
	default:
		o.files.ServeHTTP(w, r)
	}
}

// next answers once there is something that the page does not know.
func (o *overlay) next(w http.ResponseWriter, r *http.Request) {
	number, _ := strconv.Atoi(r.URL.Query().Get("scene"))
	last, _ := strconv.Atoi(r.URL.Query().Get("key"))
	device := r.URL.Query().Get("device")
	timeout := time.NewTimer(longPoll)
	defer timeout.Stop()
	for over := false; ; {
		o.mu.Lock()
		answer := struct {
			Number int    `json:"number"`
			Scene  scene  `json:"scene"`
			Keys   []key  `json:"keys"`
			Device string `json:"device"`
		}{o.number, o.scene, []key{}, o.device}
		for _, k := range o.keys {
			if k.Number > last {
				answer.Keys = append(answer.Keys, k)
			}
		}
		changed := o.changed
		o.mu.Unlock()
		if over || answer.Number != number || len(answer.Keys) > 0 || answer.Device != device {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(answer)
			return
		}
		select {
		case <-changed:
		case <-timeout.C:
			over = true
		case <-r.Context().Done():
			return
		}
	}
}
