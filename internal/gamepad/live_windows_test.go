package gamepad

import (
	"context"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestLive is a check by hand, on the controllers of this PC: it prints what
// they do and what watching them costs. It only reads.
//
//	$env:GAMEPAD_LIVE = "30s"; go test -v -run Live ./internal/gamepad
func TestLive(t *testing.T) {
	length, err := time.ParseDuration(os.Getenv("GAMEPAD_LIVE"))
	if err != nil {
		t.Skip("set GAMEPAD_LIVE to a duration to run it")
	}
	if err := procGetState.Find(); err != nil {
		t.Fatal(err)
	}
	for slot := range slots {
		const calls = 200
		var s state
		var ok bool
		began := time.Now()
		for range calls {
			s, ok = readSlot(slot)
		}
		t.Logf("slot %d: connected %v, %v a call, %+v", slot, ok, time.Since(began)/calls, s)
	}
	ctx, cancel := context.WithTimeout(context.Background(), length)
	defer cancel()
	before := cpuTime(t)
	w, err := Watch(ctx, func(e Event) { t.Log(e.Kind, e.Button, e.Controllers) })
	if err != nil {
		t.Fatal(err)
	}
	w.Wait()
	used := cpuTime(t) - before
	t.Logf("watching for %v took %v of CPU: %.3f %% of one core", length, used, 100*float64(used)/float64(length))
}

func cpuTime(t *testing.T) time.Duration {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &creation, &exit, &kernel, &user); err != nil {
		t.Fatal(err)
	}
	ticks := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration(ticks(kernel)+ticks(user)) * 100
}
