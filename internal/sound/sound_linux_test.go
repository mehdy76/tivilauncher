package sound

import (
	"errors"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"testing"

	"tivilauncher/internal/pulse"
	"tivilauncher/internal/pulse/pulsetest"
)

func TestRuns(t *testing.T) {
	const player = "/usr/lib/tivilauncher/tivilauncher-video"
	list := map[uint32]process{
		10: {image: "/usr/lib/tivilauncher/tivilauncher", parent: 1, started: 100},
		20: {image: player, parent: 10, started: 200},
		21: {image: "/usr/bin/mpv", parent: 20, started: 210},
		30: {image: "/usr/bin/mpv", parent: 10, started: 300}, // that of the user
		31: {image: "/usr/bin/mpv", parent: 20, started: 150}, // its parent died, and its number was reused
		40: {image: "/bin/dash", parent: 10, started: 400, args: []string{"/bin/sh", "/usr/bin/steam"}},
		41: {image: "/opt/steam/steam", parent: 40, started: 410},
		50: {image: "loop", parent: 51, started: 500},
		51: {image: "loop", parent: 50, started: 500},
	}
	look := func(pid uint32) (process, error) {
		p, ok := list[pid]
		if !ok {
			return p, errors.New("gone")
		}
		return p, nil
	}
	for pid, want := range map[uint32]bool{0: false, 10: false, 20: true, 21: true, 30: false, 31: false, 50: false, 99: false} {
		if got := runs(pid, player, look); got != want {
			t.Errorf("process %d: %v", pid, got)
		}
	}
	if !runs(41, "/usr/bin/steam", look) {
		t.Error("a program started by a script")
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
	if !self.is(exe) || int(self.parent) != os.Getppid() || self.started == 0 {
		t.Errorf("got %+v", self)
	}
}

func TestReadStat(t *testing.T) {
	p, err := readStat([]byte("7 (a) b) S 3 7 7 0 -1 4194560 1 0 0 0 0 0 0 0 20 0 1 0 1234 5 6\n"))
	if err != nil || p.parent != 3 || p.started != 1234 {
		t.Errorf("%+v, %v", p, err)
	}
}

func TestMuteAndHeard(t *testing.T) {
	// A program started by this test, as mpv is by the player.
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = child.Wait()
	})
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	s := &pulsetest.Server{
		Sinks: []pulsetest.Sink{{Index: 1, Name: "tv", Volumes: []uint32{pulse.Norm}, Monitor: 2}},
		Inputs: []pulsetest.Input{
			{Index: 10, Sink: 1, PID: strconv.Itoa(child.Process.Pid)},
			{Index: 11, Sink: 1, Client: 4},         // only its connection says who it is
			{Index: 12, Sink: 1, PID: "1", Peak: 1}, // somebody else
		},
		Clients: map[uint32]string{4: strconv.Itoa(os.Getpid())},
	}
	pulsetest.Start(t, s)
	muted := func() (out []bool) {
		s.Lock()
		defer s.Unlock()
		for _, in := range s.Inputs {
			out = append(out, in.Muted)
		}
		return out
	}
	if found, err := Mute(self, true); found != 2 || err != nil || !slices.Equal(muted(), []bool{true, true, false}) {
		t.Errorf("got %d, %v, %v", found, err, muted())
	}
	if heard, err := Heard(self); heard || err != nil {
		t.Errorf("muted: %v, %v", heard, err)
	}
	if found, err := Mute(self, false); found != 2 || err != nil || !slices.Equal(muted(), []bool{false, false, false}) {
		t.Errorf("got %d, %v, %v", found, err, muted())
	}
	if heard, err := Heard(self); heard || err != nil {
		t.Errorf("silent: %v, %v", heard, err)
	}
	s.Lock()
	s.Inputs[1].Peak = 0.2
	asked := slices.Clone(s.Recorded)
	s.Unlock()
	if heard, err := Heard(self); !heard || err != nil {
		t.Errorf("playing: %v, %v", heard, err)
	}
	if !slices.Equal(asked, []uint32{10, 11}) {
		t.Errorf("listened to %v", asked)
	}
	for _, exe := range []string{"/nowhere/nothing", ""} {
		if found, err := Mute(exe, true); found != 0 || err != nil {
			t.Errorf("%q: %d, %v", exe, found, err)
		}
	}
}
