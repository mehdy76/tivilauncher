package volume

import (
	"testing"
	"unsafe"
)

func state(t *testing.T) (step, steps uint32, muted int32) {
	t.Helper()
	if err := withEndpoint(func(e *object) error {
		if err := e.call("GetVolumeStepInfo", slotGetStepInfo, uintptr(unsafe.Pointer(&step)), uintptr(unsafe.Pointer(&steps))); err != nil {
			return err
		}
		return e.call("GetMute", slotGetMute, uintptr(unsafe.Pointer(&muted)))
	}); err != nil {
		t.Skipf("no audio output: %v", err)
	}
	return step, steps, muted
}

// Moves the real volume one step down and back up, for a few milliseconds.
func TestStepThereAndBack(t *testing.T) {
	before, steps, muted := state(t)
	if muted != 0 || before == 0 || before >= steps {
		t.Skipf("would change the sound for good: step %d of %d, muted %d", before, steps, muted)
	}
	if err := Step(false); err != nil {
		t.Fatal(err)
	}
	lower, _, _ := state(t)
	if err := Step(true); err != nil {
		t.Fatal(err)
	}
	after, _, _ := state(t)
	if lower != before-1 || after != before {
		t.Errorf("steps: %d, then %d, then %d", before, lower, after)
	}
}
