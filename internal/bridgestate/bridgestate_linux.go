package bridgestate

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"tivilauncher/internal/folders"
)

// The names are files of the runtime folder, locked as long as they are held. These
// are the locks of an open file (OFD) rather than flock: they can be asked about
// without being taken, so Held never makes a Hold fail.

func open(name string, flags int) (*os.File, error) {
	name = strings.TrimPrefix(name, `Local\`) // the folder is already of the session
	if name == "" || strings.ContainsAny(name, "/\\\x00") {
		return nil, fmt.Errorf("%q is not a name", name)
	}
	dir, err := folders.Runtime()
	if err != nil {
		return nil, err
	}
	// The files stay: removing one could leave two holders of the same name.
	return os.OpenFile(filepath.Join(dir, name), flags|syscall.O_NOFOLLOW, 0o600)
}

func whole() *unix.Flock_t { return &unix.Flock_t{Type: unix.F_WRLCK, Whence: io.SeekStart} }

// Hold locks a name, which the kernel releases on exit even after a crash.
func Hold(name string) (release func(), err error) {
	file, err := open(name, os.O_RDWR|os.O_CREATE)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", name, err)
	}
	if err := unix.FcntlFlock(file.Fd(), unix.F_OFD_SETLK, whole()); err != nil {
		_ = file.Close()
		if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EACCES) {
			err = ErrHeld
		}
		return nil, fmt.Errorf("lock %s: %w", name, err)
	}
	return func() { _ = file.Close() }, nil
}

// Held tells whether some process holds the name.
func Held(name string) bool {
	file, err := open(name, os.O_RDONLY)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()
	lock := whole()
	return unix.FcntlFlock(file.Fd(), unix.F_OFD_GETLK, lock) == nil && lock.Type != unix.F_UNLCK
}
