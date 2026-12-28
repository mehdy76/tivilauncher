package files

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"tivilauncher/internal/module"
)

const (
	// maxTickets are kept, each for ticketTime: a phone may ask for the rest of a long
	// download much later.
	maxTickets = 100
	ticketTime = 12 * time.Hour
	// spare is left on a disk, for the system not to be short of room.
	spare = 500 << 20
	// partial starts the name of a file while it comes.
	partial = "~tivilauncher-"
)

// ticket is a file that a phone may take. The phone only knows its id.
type ticket struct {
	path string
	at   time.Time
}

// visible refuses to a phone what is hidden, or in a hidden folder, and what belongs to
// Windows and to the programs. It may wait for the disk.
func (s *service) visible(path string) error {
	final, err := finalPath(path)
	if err != nil {
		return err
	}
	return s.shown(path, final)
}

// shown also needs what finalPath gives for the path.
func (s *service) shown(path, final string) error {
	if s.leadsToPrivate(final) {
		return errProtected
	}
	if !s.confined(final) {
		return errProtected
	}
	for _, path := range []string{path, final} {
		if s.isPrivate(path) {
			return errProtected
		}
		for ; filepath.Dir(path) != path; path = filepath.Dir(path) {
			attributes, err := s.system.attributes(path)
			if err != nil {
				return err
			}
			if attributes&(attrHidden|attrSystem) != 0 {
				return errHidden
			}
		}
	}
	return nil
}

// listForPhone leaves out what a phone may not see, without a way to ask for it.
func (s *service) listForPhone(ctx context.Context, path string) Listing {
	refused := func(status Status) Listing {
		if status == Protected {
			status = Denied
		}
		return Listing{Status: status, Entries: []Entry{}}
	}
	if status := s.look(ctx, path); status != Ready {
		return refused(status)
	}
	listing := s.list(ctx, path, false)
	shown := listing.Entries[:0]
	for _, entry := range listing.Entries {
		if !strings.HasPrefix(entry.Name, ".") && !strings.HasPrefix(entry.Name, partial) {
			shown = append(shown, entry)
		}
	}
	listing.Entries, listing.Hidden = shown, 0
	return listing
}

// look tells whether a phone may see a path.
func (s *service) look(ctx context.Context, path string) Status {
	volume, err := s.validate(path)
	if err != nil {
		return Failed
	}
	if !s.plugged(volume) {
		return Unplugged
	}
	status, ok := within(ctx, s, volume, driveTime, func(context.Context) Status { return s.statusOf(volume, s.visible(path)) })
	if !ok {
		return Slow
	}
	return status
}

// Offer is a file that a phone may take, once Ready.
type Offer struct {
	Status Status `json:"status"`
	Ticket string `json:"ticket"`
}

func (s *service) offer(ctx context.Context, path string) Offer {
	if status := s.look(ctx, path); status != Ready {
		return Offer{Status: status}
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	oldest := ""
	for id, t := range s.tickets {
		if now.Sub(t.at) > ticketTime {
			delete(s.tickets, id)
		} else if oldest == "" || t.at.Before(s.tickets[oldest].at) {
			oldest = id
		}
	}
	if len(s.tickets) >= maxTickets {
		delete(s.tickets, oldest)
	}
	id := rand.Text()
	s.tickets[id] = ticket{path, now}
	return Offer{Ready, id}
}

var errNoFile = errors.New("no such file for a phone")

// give opens the file of a ticket. What it leads to may have changed since: the file
// that is open is the one that is looked at.
func (s *service) give(ctx context.Context, id string) (*os.File, error) {
	s.mu.Lock()
	t, ok := s.tickets[id]
	s.mu.Unlock()
	if !ok || time.Since(t.at) > ticketTime {
		return nil, errNoFile
	}
	volume, err := s.validate(t.path)
	if err != nil {
		return nil, err
	}
	type opened struct {
		file *os.File
		err  error
	}
	got, ok := within(ctx, s, volume, listTime, func(ctx context.Context) opened {
		file, err := openFile(t.path)
		if err != nil {
			return opened{err: withoutPath(err)}
		}
		if err = s.givable(t.path, file); err == nil {
			err = ctx.Err() // nobody waits for it any more
		}
		if err != nil {
			_ = file.Close()
			return opened{err: err}
		}
		return opened{file: file}
	})
	if !ok {
		return nil, errNoFile
	}
	return got.file, got.err
}

func (s *service) givable(path string, file *os.File) error {
	info, err := file.Stat()
	if err != nil {
		return withoutPath(err)
	}
	if !info.Mode().IsRegular() {
		return errNoFile
	}
	final, err := openedPath(file)
	if err != nil {
		return err
	}
	return s.shown(path, final)
}

// room tells whether a file may be sent to a folder, before it is.
func (s *service) room(ctx context.Context, folder, name string, size int64) Status {
	if !validName(name) || strings.HasPrefix(name, ".") || size < 0 {
		return BadName
	}
	if status := s.look(ctx, folder); status != Ready {
		return status
	}
	volume, _ := s.validate(folder)
	status, ok := within(ctx, s, volume, driveTime, func(context.Context) Status {
		free, err := freeSpace(folder)
		if err != nil {
			return s.statusOf(volume, err)
		}
		if free < spare || uint64(size) > free-spare {
			return Full
		}
		return Ready
	})
	if !ok {
		return Slow
	}
	return status
}

// take writes a file that a phone sends, and gives the name that it has in the end. It
// never replaces another one, and leaves nothing of a file that did not come whole.
func (s *service) take(ctx context.Context, sent module.Sent) (name string, status Status, cause error) {
	if status := s.room(ctx, sent.Folder, sent.Name, sent.Size); status != Ready {
		return "", status, nil
	}
	volume, _ := s.validate(sent.Folder)
	fail := func(err error) (string, Status, error) {
		return "", s.statusOf(volume, err), withoutPath(err)
	}
	// From here on, the folder that is looked at is the one that is written in.
	folder, real, done, err := pin(sent.Folder)
	if err != nil {
		return fail(err)
	}
	defer done()
	if real != sent.Folder {
		if err := s.shown(real, real); err != nil {
			return fail(err)
		}
	}
	file, err := os.CreateTemp(folder, partial+"*.part")
	if err != nil {
		return fail(err)
	}
	kept := false
	defer func() {
		_ = file.Close()
		if !kept {
			_ = os.Remove(file.Name())
		}
	}()
	n, err := io.Copy(file, io.LimitReader(sent.Body, sent.Size+1))
	if err == nil && n != sent.Size {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		err = file.Close()
	}
	if err != nil {
		return fail(err)
	}
	if !sent.Modified.IsZero() {
		_ = os.Chtimes(file.Name(), time.Time{}, sent.Modified) // only the date of a photo
	}
	for i := 1; i < 1000; i++ {
		name = numbered(sent.Name, i)
		if err = place(file.Name(), filepath.Join(folder, name)); err == nil {
			kept = true
			return name, Ready, nil
		}
		if s.statusOf(volume, err) != Exists {
			break
		}
	}
	return fail(err)
}

// numbered is "photo.jpg", then "photo (2).jpg".
func numbered(name string, i int) string {
	if i == 1 {
		return name
	}
	ending := filepath.Ext(name)
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ending), i, ending)
}
