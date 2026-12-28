package bridgestate

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

func isolate(t *testing.T) { t.Setenv("XDG_RUNTIME_DIR", t.TempDir()) }

// The kernel frees the name of a process that was killed.
func TestCrash(t *testing.T) {
	const name = `Local\TiviLauncherTestCrash`
	if os.Getenv("HOLD_AND_WAIT") != "" {
		if _, err := Hold(name); err != nil {
			os.Exit(1)
		}
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	isolate(t)
	if Held(name) {
		t.Fatal("held before the test")
	}
	holder := exec.Command(os.Args[0], "-test.run=TestCrash")
	holder.Env = append(os.Environ(), "HOLD_AND_WAIT=1")
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Process.Kill() }()
	for deadline := time.Now().Add(10 * time.Second); !Held(name); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("never held")
		}
	}
	if _, err := Hold(name); !errors.Is(err, ErrHeld) {
		t.Errorf("Hold of what another process holds = %v", err)
	}
	_ = holder.Process.Kill()
	_ = holder.Wait()
	if Held(name) {
		t.Error("still held after a crash")
	}
	release, err := Hold(name)
	if err != nil {
		t.Fatal(err)
	}
	release()
}

// Asking never takes the name, even for a moment.
func TestHeldDoesNotDisturb(t *testing.T) {
	isolate(t)
	const name = "TiviLauncherTestAsk"
	release, err := Hold(name)
	if err != nil {
		t.Fatal(err)
	}
	release() // the file is there now
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
				Held(name)
			}
		}
	}()
	for range 2000 {
		release, err := Hold(name)
		if err != nil {
			t.Fatal(err)
		}
		release()
	}
	close(stop)
	<-done
}
