package power

import (
	"bufio"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// fakeLogind answers on a private bus: nothing here may touch the real one.
type fakeLogind struct {
	conn   *dbus.Conn
	mu     sync.Mutex
	asked  []string
	wakes  bool
	refuse bool
}

// set reads or changes the fake while the bus may be calling it.
func (f *fakeLogind) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (f *fakeLogind) do(what string, interactive bool) *dbus.Error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if interactive {
		what += " interactive"
	}
	f.asked = append(f.asked, what)
	if f.refuse {
		return dbus.NewError("org.freedesktop.DBus.Error.AccessDenied", []any{"no"})
	}
	return nil
}

func (f *fakeLogind) Suspend(interactive bool) *dbus.Error {
	if err := f.do("Suspend", interactive); err != nil {
		return err
	}
	f.mu.Lock()
	wakes := f.wakes
	f.mu.Unlock()
	if wakes {
		for _, sleeping := range []bool{true, false} {
			_ = f.conn.Emit(path, manager+".PrepareForSleep", sleeping)
		}
	}
	return nil
}
func (f *fakeLogind) Reboot(interactive bool) *dbus.Error   { return f.do("Reboot", interactive) }
func (f *fakeLogind) PowerOff(interactive bool) *dbus.Error { return f.do("PowerOff", interactive) }

func TestLogind(t *testing.T) {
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
	connect := func() *dbus.Conn {
		conn, err := dbus.Connect(strings.TrimSpace(address))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	fake := &fakeLogind{conn: connect(), wakes: true}
	if err := fake.conn.Export(fake, path, manager); err != nil {
		t.Fatal(err)
	}
	if _, err := fake.conn.RequestName(logind, 0); err != nil {
		t.Fatal(err)
	}
	client := connect()
	if err := suspend(client, 5*time.Second); err != nil {
		t.Error(err)
	}
	for _, method := range []string{"Reboot", "PowerOff"} {
		if err := ask(client, method); err != nil {
			t.Error(err)
		}
	}
	// The calls of the bus are answered on goroutines of their own.
	fake.set(func() { fake.wakes = false })
	if err := suspend(client, 100*time.Millisecond); err == nil {
		t.Error("never woke up, and no error")
	}
	fake.set(func() { fake.refuse = true })
	if err := suspend(client, 5*time.Second); err == nil {
		t.Error("refused, and no error")
	}
	want := []string{"Suspend", "Reboot", "PowerOff", "Suspend", "Suspend"}
	fake.set(func() {
		if !slices.Equal(fake.asked, want) {
			t.Errorf("asked %v", fake.asked)
		}
	})
	if ScreenOff() == nil {
		t.Error("the screen is not for this package yet")
	}
}
