package remotemic

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

// held is a driver whose button is held for that long, from the call.
func held(d time.Duration) func(context.Context, func([]int16)) (int, error) {
	return func(ctx context.Context, emit func([]int16)) (int, error) {
		emit(nil)
		for range d / (10 * time.Millisecond) {
			select {
			case <-ctx.Done():
				return 0, nil
			case <-time.After(10 * time.Millisecond):
				emit(make([]int16, rate/100))
			}
		}
		return 0, nil
	}
}

func listen(s *Source) (samples int, err error) {
	err = s.Record(context.Background(), func(sound []int16) { samples += len(sound) })
	return samples, err
}

func TestDriverFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		other := errors.New("another remote")
		s := &Source{driver: held(2 * time.Second), open: func(context.Context) (link, error) { return nil, other }}
		if samples, err := listen(s); err != nil || samples != 2*rate {
			t.Errorf("held: %d samples, %v", samples, err)
		}
		s.driver = held(200 * time.Millisecond)
		if _, err := listen(s); !errors.Is(err, errBrief) {
			t.Errorf("pressed: %v, want the microphone of the PC to take over", err)
		}
		refused := errors.New("not held")
		s.driver = func(context.Context, func([]int16)) (int, error) { return 0, refused }
		if _, err := listen(s); !errors.Is(err, refused) {
			t.Errorf("refused: %v", err)
		}
		s.driver = func(context.Context, func([]int16)) (int, error) { return 0, ErrAbsent }
		if _, err := listen(s); !errors.Is(err, other) {
			t.Errorf("no driver: %v, want the other way tried", err)
		}
	})
}

func TestStartKeepsTheFirstWords(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		calls := 0
		record := held(2 * time.Second)
		s := &Source{driver: func(ctx context.Context, emit func([]int16)) (int, error) {
			calls++
			return record(ctx, emit)
		}}
		s.Start()
		s.Start() // pressed again before anything shows
		time.Sleep(time.Second)
		if samples, err := listen(s); err != nil || samples != 2*rate || calls != 1 {
			t.Errorf("%d samples, %d recordings, %v", samples, calls, err)
		}
	})
}

func TestStartGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ended := false
		s := &Source{driver: func(ctx context.Context, _ func([]int16)) (int, error) {
			<-ctx.Done()
			ended = true
			return 0, nil
		}}
		s.Start()
		time.Sleep(claimTime + time.Second)
		synctest.Wait()
		if !ended || s.claim() != nil {
			t.Error("still recording for nobody")
		}
	})
}

func TestStoppedRecordingStopsTheDriver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &Source{driver: held(time.Minute)}
		s.Start()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := s.Record(ctx, func([]int16) {}); err != nil {
			t.Error(err)
		}
		// synctest fails if the recording goes on.
	})
}
