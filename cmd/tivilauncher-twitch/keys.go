package main

import (
	"net/http"
	"sync"
	"time"
)

// What the keys come from, as frontend/src/input/device.svelte.ts names it.
const (
	deviceRemote   = "remote"
	deviceKeyboard = "keyboard"
)

// keys remembers whether the last key came from a keyboard, rather than from the remote:
// they are the same ones, and the page cannot know.
type keys struct {
	mu      sync.Mutex
	typed   bool
	changed chan struct{} // closed at each change
}

func newKeys(typed bool) *keys { return &keys{typed: typed, changed: make(chan struct{})} }

func (k *keys) set(typed bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.typed != typed {
		k.typed = typed
		close(k.changed)
		k.changed = make(chan struct{})
	}
}

func (k *keys) state() (device string, changed <-chan struct{}) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.typed {
		return deviceKeyboard, k.changed
	}
	return deviceRemote, k.changed
}

// onKeys answers once the keys do not come from what the page knows, or with nothing
// after a while.
func (s *server) onKeys(w http.ResponseWriter, r *http.Request) {
	timeout := time.After(orderWait)
	for {
		device, changed := s.keys.state()
		if device != r.URL.Query().Get("known") {
			s.answer(w, device)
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
