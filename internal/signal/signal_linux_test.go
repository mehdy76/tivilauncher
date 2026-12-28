package signal

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func isolate(t *testing.T) { t.Setenv("XDG_RUNTIME_DIR", t.TempDir()) }

func await(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
	}
}

// What a crash leaves does not keep the next one from listening.
func TestStaleSocket(t *testing.T) {
	isolate(t)
	const name = `Local\TiviLauncherSignalStale`
	path, err := socketPath(name)
	if err != nil {
		t.Fatal(err)
	}
	old, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	_ = old.Close() // the file stays
	if Send(name) == nil {
		t.Error("sent to a socket that nobody reads")
	}
	ctx, cancel := context.WithCancel(t.Context())
	var told atomic.Int32
	block, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- Listen(ctx, name, func() {
			told.Add(1)
			<-block
		})
	}()
	await(t, "nobody listens", func() bool { return Send(name) == nil })
	await(t, "not told", func() bool { return told.Load() == 1 })
	// Many signals while one is handled neither block nor pile up.
	for range 1000 {
		if err := Send(name); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(50 * time.Millisecond)
	close(block)
	await(t, "not told again", func() bool { return told.Load() >= 2 })
	time.Sleep(50 * time.Millisecond)
	if n := told.Load(); n > 3 {
		t.Errorf("told %d times", n)
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
	if Send(name) == nil {
		t.Error("asked nobody")
	}
	if Send(`Local\a/b`) == nil {
		t.Error("a path for a name")
	}
}
