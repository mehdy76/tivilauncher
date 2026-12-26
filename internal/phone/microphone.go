package phone

import (
	"context"
	"encoding/binary"
	"sync"
	"time"
)

const (
	firstSound = 3 * time.Second
	nextSound  = time.Second // the phone sends ten times a second
	pieces     = 256         // more than the longest sentence
)

// Microphone is a voice.Source: one sentence, that the phone sends in pieces.
type Microphone struct {
	mu     sync.Mutex
	ended  bool
	pieces chan []int16

	finish sync.Once
	done   chan struct{} // closed by Finish
	text   string
	code   string
}

func newMicrophone() *Microphone {
	return &Microphone{pieces: make(chan []int16, pieces), done: make(chan struct{})}
}

// Name tells the launcher which microphone it is.
func (*Microphone) Name() string { return "phone" }

// Finish tells the phone what was understood, or a voice.Code. Only the first
// call counts.
func (m *Microphone) Finish(text, code string) {
	m.finish.Do(func() {
		m.text, m.code = text, code
		close(m.done)
	})
}

// add takes little-endian samples. It never waits.
func (m *Microphone) add(data []byte) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ended {
		return false
	}
	piece := make([]int16, len(data)/2)
	for i := range piece {
		piece[i] = int16(binary.LittleEndian.Uint16(data[2*i:]))
	}
	select {
	case m.pieces <- piece:
	default: // the sentence is over, nobody reads any more
	}
	return true
}

// end tells that the button is released.
func (m *Microphone) end() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.ended {
		m.ended = true
		close(m.pieces)
	}
}

// Record gives sound until the button is released or the phone is out of reach.
func (m *Microphone) Record(ctx context.Context, emit func([]int16)) error {
	wait := time.NewTimer(firstSound)
	defer wait.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-wait.C:
			return nil
		case piece, ok := <-m.pieces:
			if !ok {
				return nil
			}
			wait.Reset(nextSound)
			emit(piece)
		}
	}
}
