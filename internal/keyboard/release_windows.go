package keyboard

import (
	"time"

	"golang.org/x/sys/windows"

	"tivilauncher/internal/remote"
)

const (
	releasePoll = 10 * time.Millisecond
	// releaseMargin lets the window in front receive the release.
	releaseMargin = 30 * time.Millisecond
)

var procGetAsyncKeyState = windows.NewLazySystemDLL("user32.dll").NewProc("GetAsyncKeyState")

// WaitReleased waits until the keys that a remote sends to a window are up: a window
// that gets the focus meanwhile would receive their release.
func WaitReleased(limit time.Duration) {
	waited := false
	for deadline := time.Now().Add(limit); held() && time.Now().Before(deadline); {
		waited = true
		time.Sleep(releasePoll)
	}
	if waited {
		time.Sleep(releaseMargin)
	}
}

func held() bool {
	for _, key := range []remote.Key{remote.KeyEnter, remote.KeyEscape, remote.KeyBackspace, remote.KeyUp, remote.KeyDown, remote.KeyLeft, remote.KeyRight} {
		if state, _, _ := procGetAsyncKeyState.Call(uintptr(key)); state&0x8000 != 0 {
			return true
		}
	}
	return false
}
