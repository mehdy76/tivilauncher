package remotemic

import (
	"context"
	"errors"
	"time"
)

const (
	rate = 16000 // samples per second given to emit

	// brief is less than anybody takes to say an order: the button was pressed,
	// not held, and the microphone of the PC takes over.
	brief = 500 * time.Millisecond
	// claimTime is how long Start records for a call to Record.
	claimTime = 5 * time.Second
	// ahead holds more packets, of 2.5 ms each, than come in claimTime.
	ahead = 4096
)

var errBrief = errors.New("the button was not held")

// headStart is a recording that Start began before anybody listened.
type headStart struct {
	sounds chan []int16 // closed at the end
	err    error        // set before sounds is closed
	cancel context.CancelFunc
	expire *time.Timer
}

// Start records at once through the driver, for the Record that follows not to
// miss the first words. It does nothing if the button is not held, and gives up
// if Record is not called soon.
func (s *Source) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	early := &headStart{sounds: make(chan []int16, ahead), cancel: cancel}
	s.startMu.Lock()
	defer s.startMu.Unlock()
	if s.early != nil {
		cancel()
		return
	}
	s.early = early
	early.expire = time.AfterFunc(claimTime, func() {
		s.startMu.Lock()
		defer s.startMu.Unlock()
		if s.early == early {
			s.early = nil
			cancel()
		}
	})
	go func() {
		defer close(early.sounds)
		early.err = s.throughDriver(ctx, func(samples []int16) {
			select {
			case early.sounds <- append([]int16(nil), samples...):
			case <-ctx.Done():
			}
		})
	}()
}

// claim returns what Start began, if anything.
func (s *Source) claim() *headStart {
	s.startMu.Lock()
	defer s.startMu.Unlock()
	early := s.early
	if early != nil {
		s.early = nil
		early.expire.Stop()
	}
	return early
}

// give passes everything on, from the first word.
func (e *headStart) give(ctx context.Context, emit func([]int16)) error {
	defer e.cancel()
	for {
		select {
		case <-ctx.Done():
			return nil
		case samples, ok := <-e.sounds:
			if !ok {
				return e.err
			}
			emit(samples)
		}
	}
}

// throughDriver records with the driver xiaomi-remote-filter, for as long as the
// button is held. ErrAbsent means that there is no such microphone.
func (s *Source) throughDriver(ctx context.Context, emit func([]int16)) error {
	record := s.driver
	if record == nil {
		record = recordFilter
	}
	samples := 0
	lost, err := record(ctx, func(sound []int16) {
		samples += len(sound)
		emit(sound)
	})
	if err == nil && ctx.Err() == nil && samples < int(brief*rate/time.Second) {
		err = errBrief
	}
	if s.Log != nil && !errors.Is(err, ErrAbsent) {
		s.Log.Info("remote microphone", "through", "driver", "samples", samples, "lost", lost, "err", err)
	}
	return err
}
