package sound

import (
	"os"
	"testing"
	"time"
	"unsafe"
)

// TestLive mutes a program that has played something, and turns it on again:
//
//	$env:SOUND_LIVE = "C:\path\player.exe"; go test -v -run Live ./internal/sound
func TestLive(t *testing.T) {
	exe := os.Getenv("SOUND_LIVE")
	if exe == "" {
		t.Skip("set SOUND_LIVE to the path of a program to run it")
	}
	for _, muted := range []bool{true, false} {
		start := time.Now()
		found, err := Mute(exe, muted)
		t.Logf("muted %v: %d sessions, %v in %v", muted, found, err, time.Since(start))
		if found == 0 || err != nil {
			t.Error("no session changed")
		}
		if err := eachSession(func(session *object, pid uint32) error {
			volume, err := session.as(&iidSimpleVolume)
			if err != nil {
				return err
			}
			defer volume.release()
			var value int32
			if err := volume.call("GetMute", 6, uintptr(unsafe.Pointer(&value))); err != nil {
				return err
			}
			ours := runs(pid, exe, lookUp)
			t.Logf("process %d: muted %d, ours %v", pid, value, ours)
			if ours && (value != 0) != muted {
				t.Errorf("process %d not changed", pid)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}
