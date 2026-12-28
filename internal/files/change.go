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
	if err == nil && attributes&attrSystem != 0 {
		return errProtected
	}
	return err
}

var (
	errProtected = errors.New("protected")
	errHidden    = errors.New("hidden")
	errName      = errors.New("not a name for a file")
)

// change does something to a file or a folder. For a phone, only to one that it sees.
func (s *service) change(ctx context.Context, path string, phone bool, work func(at string) error) Status {
	volume, err := s.validate(path)
	if err != nil {
		return Failed
	}
	if !s.plugged(volume) {
		return Unplugged
	}
	status, ok := within(ctx, s, volume, changeTime, func(context.Context) Status {
		folder, real, done, err := pin(filepath.Dir(path))
		if err != nil {
			return s.statusOf(volume, err)
		}
		defer done()
		// Also where the folder really is, when a link led there.
		paths := []string{path}
		if real != filepath.Dir(path) {
			paths = append(paths, filepath.Join(real, filepath.Base(path)))
		}
		for _, path := range paths {
			if phone {
				if err := s.visible(path); err != nil {
					return s.statusOf(volume, err)
				}
			}
			if err := s.changeable(path); err != nil {
				return s.statusOf(volume, err)
			}
		}
		return s.statusOf(volume, work(filepath.Join(folder, filepath.Base(path))))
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
	return s.change(ctx, path, phone, func(at string) error { return place(at, filepath.Join(filepath.Dir(at), name)) })
}

var errPermanent = errors.New("not to the recycle bin")

// remove deletes to the recycle bin. Only when the disk has none for it, and with
// forever, is it deleted for good.
func (s *service) remove(ctx context.Context, path string, forever, phone bool) Status {
	return s.change(ctx, path, phone, func(at string) error {
		lost, err := s.system.recycle(at)
		switch {
		case lost && !forever:
			return errPermanent
		case lost:
			return s.system.erase(at)
		}
		if _, there := os.Lstat(at); errors.Is(there, fs.ErrNotExist) {
			return nil
		}
		// The system may have its own codes there: asking again gives a usual one.
		return errors.Join(held(at), err, errNotDone)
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
		return statusOfChangeCode(code)
	}
	return ""
}
