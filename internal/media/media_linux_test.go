package media

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// privateBus starts a bus of its own, and makes it the session one.
func privateBus(t *testing.T) string {
	t.Helper()
	cmd := exec.Command("dbus-daemon", "--session", "--nofork", "--print-address")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Skip("no dbus-daemon:", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	address = strings.TrimSpace(address)
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", address)
	return address
}

type fakePlayer struct {
	mu      sync.Mutex
	status  string
	canNext bool
	asked   []string
}

func (p *fakePlayer) said(what, status string) *dbus.Error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, what)
	if status != "" {
		p.status = status
	}
	return nil
}
func (p *fakePlayer) Pause() *dbus.Error    { return p.said("Pause", paused) }
func (p *fakePlayer) Play() *dbus.Error     { return p.said("Play", playing) }
func (p *fakePlayer) Previous() *dbus.Error { return p.said("Previous", "") }

// The bus answers on goroutines of its own: the test reads and writes under the lock.
func (p *fakePlayer) heard() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.asked)
}
func (p *fakePlayer) setNext(can bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.canNext = can
}

type skipper struct{ *fakePlayer }

func (s skipper) Next() *dbus.Error { return s.said("Next", "") }

type properties struct{ p *fakePlayer }

func (q properties) Get(_, name string) (dbus.Variant, *dbus.Error) {
	q.p.mu.Lock()
	defer q.p.mu.Unlock()
	switch name {
	case "PlaybackStatus":
		return dbus.MakeVariant(q.p.status), nil
	case "CanGoNext":
		return dbus.MakeVariant(q.p.canNext), nil
	}
	return dbus.MakeVariant(true), nil
}

func register(t *testing.T, address, name, status string) *fakePlayer {
	t.Helper()
	conn, err := dbus.Connect(address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	p := &fakePlayer{status: status, canNext: true}
	for _, export := range []struct {
		v     any
		iface string
	}{{skipper{p}, playerFace}, {properties{p}, "org.freedesktop.DBus.Properties"}} {
		if err := conn.Export(export.v, playerPath, export.iface); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.RequestName(busPrefix+name, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlayers(t *testing.T) {
	address := privateBus(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	music := register(t, address, "music.instance1", playing)
	film := register(t, address, "film", paused)
	register(t, address, proxy, playing)
	if n, err := Playing(ctx); n != 1 || err != nil {
		t.Errorf("playing: %d, %v", n, err)
	}
	// Both are of this process, so of this program.
	if n, err := Pause(ctx, self); n != 1 || err != nil {
		t.Errorf("pause: %d, %v", n, err)
	}
	if n, err := Resume(ctx, self); n != 2 || err != nil {
		t.Errorf("resume: %d, %v", n, err)
	}
	if n, err := PausePlaying(ctx); n != 2 || err != nil {
		t.Errorf("pause all: %d, %v", n, err)
	}
	if n, err := Skip(ctx, self, true); n != 2 || err != nil {
		t.Errorf("next: %d, %v", n, err)
	}
	film.setNext(false)
	if n, err := Skip(ctx, self, true); n != 1 || err == nil {
		t.Errorf("nothing next: %d, %v", n, err)
	}
	for _, exe := range []string{"/usr/bin/true", ""} {
		if n, err := Pause(ctx, exe); n != 0 || err != nil {
			t.Errorf("%q: %d, %v", exe, n, err)
		}
	}
	// No process of /usr/bin/film is there: the name of the player tells.
	if n, err := Skip(ctx, "/usr/bin/film", false); n != 1 || err != nil {
		t.Errorf("by name: %d, %v", n, err)
	}
	if !slices.Contains(music.heard(), "Next") || !slices.Contains(film.heard(), "Previous") {
		t.Errorf("asked %v and %v", music.heard(), film.heard())
	}
}

func TestRunsAParent(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if !runs(cmd.Process.Pid, self, self) {
		t.Error("the child of this program is not of it")
	}
	if runs(os.Getpid(), "/usr/bin/sleep", "/usr/bin/sleep") {
		t.Error("a child makes its parent")
	}
	if parent("/proc/"+strconv.Itoa(cmd.Process.Pid)) != os.Getpid() {
		t.Error("wrong parent")
	}
}
