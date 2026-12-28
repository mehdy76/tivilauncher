package bridgestate

import (
	"errors"
	"testing"
)

func TestHold(t *testing.T) {
	const name = `Local\TiviLauncherTestName`
	isolate(t)
	if Held(name) {
		t.Fatal("held before the test")
	}
	release, err := Hold(name)
	if err != nil {
		t.Fatal(err)
	}
	if !Held(name) {
		t.Error("not reported as held")
	}
	if _, err := Hold(name); !errors.Is(err, ErrHeld) {
		t.Errorf("second Hold = %v", err)
	}
	release()
	if Held(name) {
		t.Error("still held after release")
	}
}
