package voice

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
)

const (
	cliName    = "whisper-cli"
	serverName = "whisper-server"

	// statusNoLibrary is how the loader of Linux ends a program that lacks a library.
	statusNoLibrary = 127
)

// needed are the files without which there is no recognition. The names of its
// libraries change with the releases: the program says itself if one is missing.
var needed = []string{cliName}

// prepare lets a program of whisper find the libraries that lie beside it.
func prepare(cmd *exec.Cmd) {
	path := cmd.Dir
	if before := os.Getenv("LD_LIBRARY_PATH"); before != "" {
		path += string(os.PathListSeparator) + before
	}
	// The last value of a variable is the one that counts.
	cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+path)
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}

// launch starts a process that ends with this program, and gives how to wait for
// it. Linux kills the child when the thread that started it ends, even while the
// program goes on: that thread stays with it.
func launch(cmd *exec.Cmd) (wait func(), err error) {
	started, over := make(chan error), make(chan struct{})
	go func() {
		runtime.LockOSThread()
		err := cmd.Start()
		started <- err
		if err == nil {
			_ = cmd.Wait()
			close(over)
		}
	}()
	if err := <-started; err != nil {
		return nil, err
	}
	return func() { <-over }, nil
}

func run(cmd *exec.Cmd) error {
	runtime.LockOSThread() // see launch
	defer runtime.UnlockOSThread()
	return cmd.Run()
}

// missingLibrary says what a program that did not start lacks, if that is why.
func missingLibrary(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == statusNoLibrary {
		return errors.New("a library of whisper is missing")
	}
	return nil
}
