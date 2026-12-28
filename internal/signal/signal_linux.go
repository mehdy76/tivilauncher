package signal

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"tivilauncher/internal/bridgestate"
	"tivilauncher/internal/folders"
)

// A signal is a datagram to the socket of the listener. As with a Windows event,
// it is lost when nobody listens.

const retry = 100 * time.Millisecond

// socketPath drops the "Local\" of Windows: the folder is already of the session.
func socketPath(name string) (string, error) {
	name = strings.TrimPrefix(name, `Local\`)
	if name == "" || strings.ContainsAny(name, "/\\\x00") {
		return "", fmt.Errorf("signal %q: not a name", name)
	}
	dir, err := folders.Runtime()
	return filepath.Join(dir, name+".sock"), err
}

// Send fails when nobody listens.
func Send(name string) error {
	path, err := socketPath(name)
	if err != nil {
		return err
	}
	socket, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_DGRAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer func() { _ = syscall.Close(socket) }()
	// A full queue means that a signal already waits: never block on it.
	err = syscall.Sendto(socket, []byte{1}, syscall.MSG_DONTWAIT, &syscall.SockaddrUnix{Name: path})
	if err != nil && !errors.Is(err, syscall.EAGAIN) {
		return fmt.Errorf("signal %s: %w", name, err)
	}
	return nil
}

// Listen calls received after each signal, or several of them, until ctx ends.
func Listen(ctx context.Context, name string, received func()) error {
	path, err := socketPath(name)
	if err != nil {
		return err
	}
	// Only one listens at a time. The kernel frees the lock of one that crashed,
	// whose socket is then replaced.
	release, err := bridgestate.Hold(filepath.Base(path) + ".lock")
	for errors.Is(err, bridgestate.ErrHeld) {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(retry):
		}
		release, err = bridgestate.Hold(filepath.Base(path) + ".lock")
	}
	if err != nil {
		return err
	}
	defer release()
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	socket, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: path, Net: "unixgram"})
	if err != nil {
		return err
	}
	// The path goes first, for Send to fail from then on.
	defer func() {
		_ = os.Remove(path)
		_ = socket.Close()
	}()
	// Read at once, so that signals sent during received make one call.
	waiting, failed := make(chan struct{}, 1), make(chan error, 1)
	go func() {
		buffer := make([]byte, 1)
		for {
			if _, err := socket.Read(buffer); err != nil {
				failed <- err
				return
			}
			select {
			case waiting <- struct{}{}:
			default:
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-failed:
			return err
		case <-waiting:
		}
		if ctx.Err() != nil {
			return nil
		}
		received()
	}
}
