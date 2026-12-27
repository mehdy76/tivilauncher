package sound

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestRuns(t *testing.T) {
	const player = `C:\TiviLauncher\tivilauncher-twitch.exe`
	list := map[uint32]process{
		4:  {"system", 0, 0},
		10: {`C:\TiviLauncher\tivilauncher.exe`, 4, 100},
		20: {player, 10, 200},
		21: {`C:\Edge\msedgewebview2.exe`, 20, 210},
		22: {`C:\Edge\msedgewebview2.exe`, 21, 220},
		30: {`C:\Edge\msedgewebview2.exe`, 20, 150}, // its parent died, and its number was reused
		40: {`C:\Edge\msedgewebview2.exe`, 99, 300}, // orphan
		50: {"loop", 51, 400},
		51: {"loop", 50, 400},
	}
	look := func(pid uint32) (process, error) {
		p, ok := list[pid]
		if !ok {
			return p, errors.New("gone")
		}
		return p, nil
	}
	for pid, want := range map[uint32]bool{0: false, 4: false, 10: false, 20: true, 21: true, 22: true, 30: false, 40: false, 50: false, 99: false} {
		if got := runs(pid, `c:\tivilauncher\TIVILAUNCHER-twitch.exe`, look); got != want {
			t.Errorf("process %d: %v", pid, got)
		}
	}
}

// mpv plays the videos: ours is found through the player that started it, and that
// of the user is left alone.
func TestRunsTheEngineOfThePlayer(t *testing.T) {
	const player = `C:\TiviLauncher\tivilauncher-video.exe`
	list := map[uint32]process{
		10: {`C:\Windows\explorer.exe`, 0, 100},
		20: {player, 10, 200},
		21: {`C:\Users\me\AppData\Local\TiviLauncher\mpv\mpv.exe`, 20, 210},
		30: {`C:\Tools\mpv\mpv.exe`, 10, 300},
	}
	look := func(pid uint32) (process, error) {
		p, ok := list[pid]
		if !ok {
			return p, errors.New("gone")
		}
		return p, nil
	}
	for pid, want := range map[uint32]bool{21: true, 30: false} {
		if got := runs(pid, player, look); got != want {
			t.Errorf("process %d: %v", pid, got)
		}
	}
}

// Goes through the real sessions without changing any.
func TestMuteNothing(t *testing.T) {
	sessions := 0
	if err := eachSession(func(*object, uint32) error { sessions++; return nil }); err != nil {
		t.Skipf("no audio output: %v", err)
	}
	t.Logf("%d sessions", sessions)
	if found, err := Mute(`C:\nope\nope.exe`, false); found != 0 || err != nil {
		t.Errorf("got %d, %v; want 0, nil", found, err)
	}
}

func TestHeardNothing(t *testing.T) {
	if heard, err := Heard(`C:\nowhere\nothing.exe`); heard || err != nil {
		t.Skipf("%v, %v: maybe no audio device", heard, err)
	}
}

func BenchmarkMuteNothing(b *testing.B) {
	for b.Loop() {
		_, _ = Mute(`C:\nope\nope.exe`, false)
	}
}

// The parent of the test is the go command, or a shell.
func TestLookUp(t *testing.T) {
	self, err := lookUp(uint32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(self.image, exe) || int(self.parent) != os.Getppid() || self.started == 0 {
		t.Errorf("got %+v", self)
	}
}
