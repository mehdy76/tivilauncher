package files

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// Statuses of a change, besides those of a folder. Ready means that it was done.
const (
	Protected Status = "protected" // it belongs to Windows or to the programs
	Exists    Status = "exists"    // something already has that name
	BadName   Status = "name"      // Windows would not take it
	InUse     Status = "used"      // by a program
	Permanent Status = "permanent" // it can only be deleted for good, and was not
	Full      Status = "full"      // the disk has no room
)

// changeTime is long: a folder deleted for good may hold thousands of files. What is
// not over by then goes on.
const changeTime = 90 * time.Second

// under tells whether a path is a folder, or in it.
func under(path, folder string) bool {
	folder = strings.TrimSuffix(folder, `\`)
	return len(path) >= len(folder) && strings.EqualFold(path[:len(folder)], folder) && (len(path) == len(folder) || path[len(folder)] == '\\')
}

func (s *service) isPrivate(path string) bool {
	return slices.ContainsFunc(s.system.private(), func(folder string) bool { return under(path, folder) })
}

// leadsToPrivate is isPrivate for what finalPath gives: Windows may name a private folder
// by a link or by a short name. It may wait for the disk.
func (s *service) leadsToPrivate(final string) bool {
	return slices.ContainsFunc(s.system.private(), func(folder string) bool {
		real, err := finalPath(folder)
		return err == nil && under(final, real)
	})
}

// mustStay only looks at the path, never at the disk.
func (s *service) mustStay(path string) bool {
	fixed := append(s.system.private(), s.system.anchors()...)
	for _, place := range s.system.places() {
		fixed = append(fixed, place.Path)
	}
	return filepath.Dir(path) == path || s.isPrivate(path) || slices.ContainsFunc(fixed, func(folder string) bool { return under(folder, path) })
}

// changeable refuses what Windows and the programs need, and the folders that hold it.
// It may wait for the disk.
func (s *service) changeable(path string) error {
	if s.mustStay(path) {
		return errProtected
	}
	parent, err := finalPath(filepath.Dir(path))
	if err != nil {
		return err
	}
	if final := filepath.Join(parent, filepath.Base(path)); s.mustStay(final) || s.leadsToPrivate(final) {
		return errProtected
	}
	attributes, err := s.system.attributes(path)
	if err == nil && attributes&windows.FILE_ATTRIBUTE_SYSTEM != 0 {
		return errProtected
	}
	return err
}

var (
	errProtected = errors.New("protected")
	errHidden    = errors.New("hidden")
	errName      = errors.New("not a name for a file")
)

// validName is stricter than Windows, which would drop a last dot, and refuses the two
// files that tell it how to show a folder and a disk.
func validName(name string) bool {
	return name != "" && name == strings.TrimSpace(name) && !strings.HasSuffix(name, ".") && filepath.IsLocal(name) &&
		len(utf16.Encode([]rune(name))) <= 255 && !strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(`\/:*?"<>|`, r) }) &&
		!strings.EqualFold(name, "desktop.ini") && !strings.EqualFold(name, "autorun.inf")
}

// change does something to a file or a folder. For a phone, only to one that it sees.
func (s *service) change(ctx context.Context, path string, phone bool, work func() error) Status {
	volume, err := s.allowed(path, phone)
	if err != nil {
		return Failed
	}
	// The settings of the PC would lead nowhere.
	if !phone && slices.ContainsFunc(s.chosen(), func(folder string) bool { return under(folder, path) }) {
		return Protected
	}
	if !s.plugged(volume) {
		return Unplugged
	}
	status, ok := within(ctx, s, volume, changeTime, func(context.Context) Status {
		if phone {
			if err := s.visible(path); err != nil {
				return s.statusOf(volume, err)
			}
		}
		if err := s.changeable(path); err != nil {
			return s.statusOf(volume, err)
		}
		return s.statusOf(volume, work())
	})
	if !ok {
		return Slow
	}
	return status
}

func (s *service) rename(ctx context.Context, path, name string, phone bool) Status {
	if !validName(name) || phone && strings.HasPrefix(name, ".") {
		return BadName
	}
	return s.change(ctx, path, phone, func() error { return place(path, filepath.Join(filepath.Dir(path), name)) })
}

var errPermanent = errors.New("not to the recycle bin")

// remove deletes to the recycle bin. Only when the disk has none for it, and with
// forever, is it deleted for good.
func (s *service) remove(ctx context.Context, path string, forever, phone bool) Status {
	return s.change(ctx, path, phone, func() error {
		lost, err := s.system.recycle(path)
		switch {
		case lost && !forever:
			return errPermanent
		case lost:
			return s.system.erase(path)
		}
		if _, there := os.Lstat(path); errors.Is(there, fs.ErrNotExist) {
			return nil
		}
		// Windows has its own codes there: asking again gives a usual one.
		return errors.Join(held(path), err, errNotDone)
	})
}

var errNotDone = errors.New("still there")

// statusOfChange is for the errors that a folder which is only read never gives.
func statusOfChange(err error) Status {
	switch {
	case errors.Is(err, errProtected):
		return Protected
	case errors.Is(err, errPermanent):
		return Permanent
	case errors.Is(err, errName):
		return BadName
	case errors.Is(err, errHidden):
		return Denied
	}
	if code, ok := errors.AsType[syscall.Errno](err); ok {
		switch code {
		case windows.ERROR_ALREADY_EXISTS, windows.ERROR_FILE_EXISTS:
			return Exists
		case windows.ERROR_SHARING_VIOLATION, windows.ERROR_LOCK_VIOLATION, windows.ERROR_USER_MAPPED_FILE:
			return InUse
		case windows.ERROR_DISK_FULL, windows.ERROR_HANDLE_DISK_FULL, windows.ERROR_FILE_TOO_LARGE:
			return Full
		}
	}
	return ""
}
