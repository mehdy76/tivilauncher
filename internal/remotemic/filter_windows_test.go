package remotemic

import (
	"context"
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

// Needs the remote and the driver 1.1.0. Nobody holds the button.
func TestDriverRefusesWithoutTheButton(t *testing.T) {
	heard := false
	_, err := recordFilter(context.Background(), func([]int16) { heard = true })
	if errors.Is(err, ErrAbsent) {
		t.Skip("no microphone:", err)
	}
	if heard || !errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		t.Errorf("heard %v, %v", heard, err)
	}
}
