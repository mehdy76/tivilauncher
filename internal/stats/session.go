package stats

import (
	"sync"
	"time"
)

// idle is how long after the last look everything is released.
const idle = 4 * time.Second

// Session samples for as long as somebody keeps asking.
type Session struct {
	mu      sync.Mutex
	sampler *sampler
	asked   time.Time
	timer   *time.Timer
}

// Sample looks at the PC. The first one of a look has no rates: they compare it
// with the one before.
func (s *Session) Sample() Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sampler == nil {
		s.sampler = newSampler()
		s.timer = time.AfterFunc(idle, s.release)
	}
	s.timer.Reset(idle)
	s.asked = time.Now()
	return s.sampler.sample()
}

func (s *Session) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Somebody may have asked while this one waited for the lock.
	if s.sampler != nil && time.Since(s.asked) >= idle {
		s.close()
	}
}

// Close releases everything at once.
func (s *Session) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sampler != nil {
		s.close()
	}
}

func (s *Session) close() {
	s.timer.Stop()
	s.sampler.close()
	s.sampler, s.timer = nil, nil
}
