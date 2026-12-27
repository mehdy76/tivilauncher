package assistant

import (
	"slices"
	"sync"
)

// Memory is what "the next one" or "the other one" refer to, from a question to the
// next. It is not saved. Its methods can be called from any goroutine, and the zero
// value is ready.
type Memory struct {
	mu      sync.Mutex
	request string
	results []Choice // of that request, as they were numbered or shown
	played  Choice   // the last one, whoever started it; no ID when none
}

// Played remembers what was just started.
func (m *Memory) Played(c Choice) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.played = c
}

// Forget drops what comes from a source, whose account is gone.
func (m *Memory) Forget(source string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.results = slices.DeleteFunc(slices.Clone(m.results), func(c Choice) bool { return c.Source == source })
	if m.played.Source == source {
		m.played = Choice{}
	}
}

func (m *Memory) offered(request string, results []Choice) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.request, m.results = request, slices.Clone(results)
}

func (m *Memory) recall() (request string, results []Choice, played Choice) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.request, slices.Clone(m.results), m.played
}

// Names are the titles of the last results, and who made them.
func (m *Memory) Names() (names []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.results[:min(len(m.results), maxChoices)] {
		names = append(names, c.Title)
		if c.Source != SourceJellyfin && c.By != "" {
			names = append(names, c.By)
		}
	}
	return names
}
