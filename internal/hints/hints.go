// Package hints tells the page of a player whether the last key came from a keyboard,
// rather than from the remote: they are the same ones, and the page cannot know.
package hints

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// What the keys come from, as frontend/src/input/device.svelte.ts names it.
const (
	Remote   = "remote"
	Keyboard = "keyboard"
)

// wait is how long the page waits for a change before asking again.
const wait = 25 * time.Second

// Keys remembers what the last key came from.
type Keys struct {
	mu      sync.Mutex
	typed   bool
	changed chan struct{} // closed at each change
}

// NewKeys starts with a keyboard, or the remote.
func NewKeys(typed bool) *Keys { return &Keys{typed: typed, changed: make(chan struct{})} }

// Set tells whether a key was typed on a keyboard.
func (k *Keys) Set(typed bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.typed != typed {
		k.typed = typed
		close(k.changed)
		k.changed = make(chan struct{})
	}
}

func (k *Keys) state() (device string, changed <-chan struct{}) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.typed {
		return Keyboard, k.changed
	}
	return Remote, k.changed
}

// ServeHTTP answers once the keys do not come from what the page knows, or with nothing
// after a while.
func (k *Keys) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	timeout := time.After(wait)
	for {
		device, changed := k.state()
		if device != r.URL.Query().Get("known") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(device) // a page that has gone needs no answer
			return
		}
		select {
		case <-changed:
		case <-timeout:
			w.WriteHeader(http.StatusNoContent)
			return
		case <-r.Context().Done():
			return
		}
	}
}
