package media

import (
	"context"
	"errors"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/winrt"
)

var procGetProcessHandleCount = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetProcessHandleCount")

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// skipIfPlaying keeps the tests from pausing what the user is listening to.
func skipIfPlaying(t *testing.T) {
	t.Helper()
	playing, err := run(testContext(t), func(_, settle context.Context) (int, error) {
		n := 0
		err := eachPlaying(settle, func(*winrt.Object) error { n++; return nil })
		return n, err
	})
	if err != nil {
		t.Fatal(err)
	}
	if playing > 0 {
		t.Skipf("%d media sessions are playing", playing)
	}
}

func handleCount(t *testing.T) uint32 {
	t.Helper()
	var n uint32
	if ok, _, err := procGetProcessHandleCount.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&n))); ok == 0 {
		t.Fatal(err)
	}
	return n
}

func pauseNothing(t *testing.T, times int) {
	t.Helper()
	for i := range times {
		if n, err := PausePlaying(testContext(t)); n != 0 || err != nil {
			t.Fatalf("call %d: got %d, %v; want 0, nil", i, n, err)
		}
	}
}

func TestPausePlayingNothing(t *testing.T) {
	skipIfPlaying(t)
	pauseNothing(t, 1)
}

func TestRepeatedCallsDoNotLeak(t *testing.T) {
	skipIfPlaying(t)
	pauseNothing(t, 20) // let the thread pools of COM and Go settle
	before := handleCount(t)
	pauseNothing(t, 200)
	after := handleCount(t)
	t.Logf("handles: %d before, %d after", before, after)
	if after > before+50 {
		t.Errorf("handles grew from %d to %d over 200 calls", before, after)
	}
}

func TestConcurrentCalls(t *testing.T) {
	skipIfPlaying(t)
	errs := make(chan error)
	ctx := testContext(t)
	for range 16 {
		go func() {
			_, err := PausePlaying(ctx)
			errs <- err
		}()
	}
	for range 16 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}

func TestCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	n, err := PausePlaying(ctx)
	if n != 0 || !errors.Is(err, context.Canceled) {
		t.Errorf("got %d, %v; want 0, context.Canceled", n, err)
	}
	if d := time.Since(start); d > 100*time.Millisecond {
		t.Errorf("returned after %v", d)
	}
}

// A stuck COM call must hold neither its caller nor the next one.
func TestCancelWhileStuck(t *testing.T) {
	release := make(chan struct{})
	stuck := func(_, _ context.Context) (int, error) { <-release; return 0, nil }
	for _, work := range []func(_, _ context.Context) (int, error){stuck, pausePlaying} {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		start := time.Now()
		_, err := run(ctx, work)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v, want context.DeadlineExceeded", err)
		}
		if d := time.Since(start); d > 500*time.Millisecond {
			t.Errorf("returned after %v", d)
		}
	}
	close(release)
	if _, err := run(testContext(t), func(_, _ context.Context) (int, error) { return 0, nil }); err != nil {
		t.Errorf("after the stuck call ended: %v", err)
	}
}

// Cancelling at arbitrary points must not crash nor block later calls.
func TestCancelMidway(t *testing.T) {
	skipIfPlaying(t)
	for i := range 50 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(i)*200*time.Microsecond)
		if _, err := PausePlaying(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
			t.Error(err)
		}
		cancel()
	}
	pauseNothing(t, 1)
}
