package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"tivilauncher/internal/module"
)

const (
	// maxEntries of a folder are shown. More would not be looked through with arrows.
	maxEntries = 20_000
	// maxWaiting requests may wait for the same disk: Windows cannot take them back.
	maxWaiting = 4
	listTime   = 20 * time.Second
	driveTime  = 6 * time.Second
)

// Status is what became of a request.
type Status string

// Statuses of a drive or of a folder.
const (
	Ready       Status = "ready"
	Denied      Status = "denied"
	Gone        Status = "gone"        // the folder is not there any more
	Unplugged   Status = "unplugged"   // nor its disk
	Unreachable Status = "unreachable" // the network does not lead there
	Slow        Status = "slow"        // no answer in time
	Failed      Status = "failed"
)

// Drive is a disk with a letter.
type Drive struct {
	Path string `json:"path"` // such as C:\
	Type string `json:"type"` // fixed, removable, network, optical or memory
}

// Place is a usual folder of the user.
type Place struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// Start is where to go from. It never waits for a disk.
type Start struct {
	Drives []Drive `json:"drives"`
	Places []Place `json:"places"`
	// Favourites are paths that the user chose. Their drive may be away.
	Favourites []string `json:"favourites"`
	// Photos are the folders of photos chosen on the PC. Phones are not told.
	Photos []string `json:"photos,omitempty"`
}

// Volume is what a disk tells of itself, once it answers.
type Volume struct {
	Status Status `json:"status"`
	Label  string `json:"label"` // possibly empty, or the share of a network drive
	Total  uint64 `json:"total"`
	Free   uint64 `json:"free"`
}

// Entry is a file or a folder.
type Entry struct {
	Name     string `json:"name"`
	Kind     Kind   `json:"kind"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"` // in milliseconds since 1970, or 0
	Hidden   bool   `json:"hidden"`
	// Picture is what the page asks for a picture with. Phones are not told, nor when it
	// was taken, in milliseconds too, which is known only in the chosen folders.
	Picture string `json:"picture,omitempty"`
	Taken   int64  `json:"taken,omitempty"`
}

// Listing is a folder. The page sorts it.
type Listing struct {
	Status  Status  `json:"status"`
	Entries []Entry `json:"entries"`
	Hidden  int     `json:"hidden"` // how many were left out
	Cut     bool    `json:"cut"`    // it has more than maxEntries

	cause error
}

// system is what Windows tells.
type system interface {
	drives() []Drive
	places() []Place
	volume(root string) (Volume, error) // may wait for long
	private() []string
	anchors() []string
	attributes(path string) (uint32, error)     // may wait too
	recycle(path string) (lost bool, err error) // and this
	erase(path string) error                    // for good
}

type service struct {
	system   system
	pictures module.Pictures // nil without any
	mu       sync.Mutex
	waiting  map[string]int // by volume
	tickets  map[string]ticket
}

func newService(s system) *service {
	return &service{system: s, waiting: make(map[string]int), tickets: make(map[string]ticket)}
}

func (s *service) start() Start {
	return Start{Drives: s.system.drives(), Places: s.system.places()}
}

var errPath = errors.New("not a path that can be listed")

// volumeOf refuses devices, streams, ways up, and whatever is not a whole path written
// the usual way.
func volumeOf(path string) (string, error) {
	if path != filepath.Clean(path) || !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00/?*\"<>|") {
		return "", errPath
	}
	volume := filepath.VolumeName(path)
	rest := strings.TrimPrefix(path[len(volume):], `\`)
	if strings.HasPrefix(volume, `\\.`) || strings.Contains(rest, ":") || rest != "" && !filepath.IsLocal(rest) {
		return "", errPath
	}
	return strings.ToUpper(volume), nil
}

// validate accepts the drives and what is under them, and usual folders that Windows
// was told to keep on a share. Any other share is refused, as Windows signs in to
// whatever server a path names.
func (s *service) validate(path string) (volume string, err error) {
	if volume, err = volumeOf(path); err != nil {
		return "", err
	}
	if len(volume) == 2 && volume[1] == ':' {
		return volume, nil
	}
	for _, place := range s.system.places() {
		if strings.EqualFold(path, place.Path) || len(path) > len(place.Path) && path[len(place.Path)] == '\\' && strings.EqualFold(path[:len(place.Path)], place.Path) {
			return volume, nil
		}
	}
	return "", errPath
}

// allowed also accepts, on the TV, the folders of photos chosen on the PC and what is
// under them: the user named their server.
func (s *service) allowed(path string, phone bool) (volume string, err error) {
	if volume, err = s.validate(path); err == nil || phone {
		return volume, err
	}
	if volume, wrong := volumeOf(path); wrong == nil && slices.ContainsFunc(s.chosen(), func(folder string) bool { return under(path, folder) }) {
		return volume, nil
	}
	return "", err
}

// chosen are the folders of photos.
func (s *service) chosen() []string {
	if s.pictures == nil {
		return nil
	}
	return s.pictures.Folders()
}

func (s *service) plugged(volume string) bool {
	return !strings.HasSuffix(volume, ":") || slices.ContainsFunc(s.system.drives(), func(d Drive) bool {
		return strings.EqualFold(d.Path, volume+`\`)
	})
}

// within waits for work for some time only: a disk that sleeps or a server that is off
// may keep Windows for minutes. What nobody waits for any more ends by itself.
func within[T any](ctx context.Context, s *service, volume string, limit time.Duration, work func(context.Context) T) (answer T, ok bool) {
	s.mu.Lock()
	if s.waiting[volume] >= maxWaiting {
		s.mu.Unlock()
		return answer, false
	}
	s.waiting[volume]++
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	done := make(chan T, 1)
	go func() {
		defer func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.waiting[volume]--; s.waiting[volume] == 0 {
				delete(s.waiting, volume)
			}
		}()
		done <- work(ctx)
	}()
	select {
	case answer = <-done:
		return answer, true
	case <-ctx.Done():
		return answer, false
	}
}

func (s *service) drive(ctx context.Context, root string) Volume {
	volume, err := s.validate(root)
	if err != nil || len(root) != 3 {
		return Volume{Status: Failed}
	}
	if !s.plugged(volume) {
		return Volume{Status: Unplugged}
	}
	answer, ok := within(ctx, s, volume, driveTime, func(context.Context) Volume {
		v, err := s.system.volume(root)
		v.Status = s.statusOf(volume, err)
		return v
	})
	if !ok {
		return Volume{Status: Slow}
	}
	return answer
}

// check tells whether a folder is still there, without reading it.
func (s *service) check(ctx context.Context, path string) Status {
	volume, err := s.allowed(path, false)
	if err != nil {
		return Failed
	}
	if !s.plugged(volume) {
		return Unplugged
	}
	status, ok := within(ctx, s, volume, driveTime, func(context.Context) Status {
		_, err := os.Stat(path)
		return s.statusOf(volume, err)
	})
	if !ok {
		return Slow
	}
	return status
}

func (s *service) list(ctx context.Context, path string, hidden, phone bool) Listing {
	volume, err := s.allowed(path, phone)
	if err != nil {
		return Listing{Status: Failed, Entries: []Entry{}, cause: err}
	}
	if !s.plugged(volume) {
		return Listing{Status: Unplugged, Entries: []Entry{}}
	}
	listing, ok := within(ctx, s, volume, listTime, func(ctx context.Context) Listing {
		pictures := s.pictures
		if phone {
			pictures = nil
		}
		listing, err := read(ctx, path, hidden, maxEntries, pictures)
		if listing.Status = s.statusOf(volume, err); err != nil {
			listing = Listing{Status: listing.Status, Entries: []Entry{}, cause: withoutPath(err)}
		}
		return listing
	})
	if !ok {
		return Listing{Status: Slow, Entries: []Entry{}}
	}
	return listing
}

// cover is a picture that stands for a folder, or "".
func (s *service) cover(ctx context.Context, path string) string {
	return ofPictures(ctx, s, path, func(ctx context.Context) string { return s.pictures.Cover(ctx, path) })
}

// taken is when a picture was, in milliseconds since 1970, or 0.
func (s *service) taken(ctx context.Context, path string) int64 {
	return ofPictures(ctx, s, path, func(context.Context) int64 {
		if at := s.pictures.Taken(path); at.Year() > 1900 {
			return at.UnixMilli()
		}
		return 0
	})
}

// ofPictures asks the pictures about a path, and gives nothing when they do not answer.
func ofPictures[T any](ctx context.Context, s *service, path string, work func(context.Context) T) (none T) {
	volume, err := s.allowed(path, false)
	if err != nil || s.pictures == nil || !s.plugged(volume) {
		return none
	}
	answer, _ := within(ctx, s, volume, driveTime, work)
	return answer
}

// read lists a folder. On Windows the listing already has sizes and dates: nothing is
// asked about each file, and one that is in the cloud is not downloaded.
func read(ctx context.Context, path string, hidden bool, most int, pictures module.Pictures) (Listing, error) {
	listing := Listing{Entries: []Entry{}}
	folder, err := os.Open(path)
	if err != nil {
		return listing, err
	}
	defer folder.Close()
	for {
		batch, err := folder.ReadDir(512)
		for _, item := range batch {
			info, err := item.Info()
			if err != nil {
				continue // removed meanwhile
			}
			entry := entryOf(info)
			if entry.Hidden && !hidden {
				listing.Hidden++
				continue
			}
			if len(listing.Entries) == most {
				listing.Cut = true
				return listing, nil
			}
			if entry.Kind == Picture && pictures != nil {
				picture := pictures.Picture(path, info)
				entry.Picture = picture.ID
				if !picture.Taken.IsZero() {
					entry.Taken = picture.Taken.UnixMilli()
				}
			}
			listing.Entries = append(listing.Entries, entry)
		}
		if errors.Is(err, io.EOF) {
			return listing, nil
		}
		if err != nil {
			return listing, err
		}
		if err := ctx.Err(); err != nil {
			return listing, err
		}
	}
}

func entryOf(info fs.FileInfo) Entry {
	entry := Entry{Name: info.Name(), Size: info.Size()}
	if at := info.ModTime(); at.Year() > 1980 { // some disks do not know
		entry.Modified = at.UnixMilli()
	}
	folder := info.IsDir()
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		entry.Hidden = data.FileAttributes&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM) != 0
		// Also a junction or a link to a folder.
		folder = folder || data.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0
	}
	if folder {
		entry.Kind, entry.Size = Folder, 0
	} else {
		entry.Kind = kindOf(entry.Name)
	}
	return entry
}

// withoutPath keeps the names of the folders out of the log.
func withoutPath(err error) error {
	if at, ok := errors.AsType[*fs.PathError](err); ok {
		return at.Err
	}
	return err
}

func (s *service) statusOf(volume string, err error) Status {
	if err == nil {
		return Ready
	}
	if status := statusOfChange(err); status != "" {
		return status
	}
	var status Status
	code, ok := errors.AsType[syscall.Errno](err)
	switch {
	case ok:
		status = statusOfCode(code)
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		status = Slow
	default:
		status = Failed
	}
	// Whatever Windows says of a disk that has just been pulled out.
	if status != Denied && !s.plugged(volume) {
		return Unplugged
	}
	return status
}
