package photos

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"tivilauncher/internal/atomicfile"
)

const (
	// How old a reading may be when the screen is opened, before another one.
	stale = 2 * time.Minute
	// Enough for half an hour of screensaver, after which the screen is black.
	sampleSize = 90
	saveEvery  = 2000 // files whose date was read, not to lose them all if stopped
	takenForm  = "2006-01-02T15:04:05"
)

// Library knows the photos of the chosen folders.
type Library struct {
	log     *slog.Logger
	folders []string
	index   string // file of what was read in the photos, not to read it again
	cache   cache
	gate    gate
	changed func()
	refresh chan struct{}

	mu      sync.Mutex
	state   State
	byID    map[string]*photo
	albums  []Album
	lists   map[string][]Photo // by album
	scanned time.Time
}

type photo struct {
	file
	taken time.Time // zero when the camera did not say
}

// known is what the index remembers of a file.
type known struct {
	Size  int64     `json:"s"`
	Mod   time.Time `json:"m"`
	Taken time.Time `json:"t,omitzero"`
}

// New keeps what it makes in dir. changed is called when the state has.
func New(log *slog.Logger, dir string, folders []string, changed func()) *Library {
	workers := 1
	if runtime.NumCPU() >= 4 {
		workers = 2
	}
	l := &Library{
		log: log, folders: folders, index: filepath.Join(dir, "index.json"), changed: changed,
		cache: cache{dir: filepath.Join(dir, "small"), limit: cacheLimit}, gate: gate{free: workers},
		refresh: make(chan struct{}, 1), byID: map[string]*photo{}, lists: map[string][]Photo{},
		state: State{Status: StatusScanning, Sample: []string{}},
	}
	if len(folders) == 0 {
		l.state.Status = StatusUnconfigured
	}
	return l
}

// Run reads the folders at once, then each time Refresh asks.
func (l *Library) Run(ctx context.Context) {
	if len(l.folders) == 0 {
		return
	}
	for {
		l.scan(ctx)
		select {
		case <-ctx.Done():
			return
		case <-l.refresh:
		}
	}
}

// Refresh reads the folders again, unless that was just done.
func (l *Library) Refresh() {
	l.mu.Lock()
	recent := !l.scanned.IsZero() && time.Since(l.scanned) < stale && l.state.Status == StatusReady
	l.mu.Unlock()
	if recent {
		return
	}
	select {
	case l.refresh <- struct{}{}:
	default:
	}
}

// State is what the home screen shows of the library.
func (l *Library) State() State {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.state
}

// Albums are those with the latest photos first.
func (l *Library) Albums() []Album {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.albums)
}

// Photos are those of an album, in the order they were taken.
func (l *Library) Photos(album string) []Photo {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.lists[album])
}

func idOf(parts ...any) string {
	sum := sha256.Sum256([]byte(fmt.Sprint(parts...)))
	return hex.EncodeToString(sum[:12])
}

func (l *Library) scan(ctx context.Context) {
	l.mu.Lock()
	l.state.Busy = true
	first := l.scanned.IsZero()
	l.mu.Unlock()
	l.changed()

	var files []file
	skipped, reached := 0, false
	for _, root := range l.folders {
		var n int
		var ok bool
		files, n, ok = walk(ctx, filepath.Clean(root), files)
		skipped, reached = skipped+n, reached || ok
	}
	if ctx.Err() != nil {
		return
	}
	if !reached {
		l.log.Warn("no photo folder answers")
		l.mu.Lock()
		l.state = State{Status: StatusUnreachable, Revision: l.state.Revision + 1, Sample: []string{}}
		l.byID, l.albums, l.lists = map[string]*photo{}, nil, map[string][]Photo{}
		l.mu.Unlock()
		l.changed()
		return
	}

	old := l.readIndex()
	all := make([]*photo, 0, len(files))
	var unread []*photo
	seen := make(map[string]bool, len(files)) // a folder chosen twice
	for _, f := range files {
		if key := strings.ToLower(f.path); seen[key] {
			continue
		} else {
			seen[key] = true
		}
		p := &photo{file: f}
		if k, ok := old[f.path]; ok && k.Size == f.size && k.Mod.Equal(f.mod) {
			p.taken = k.Taken
		} else if !f.cloud {
			unread = append(unread, p)
		}
		all = append(all, p)
	}
	// The dates take long on a network share: what is there shows at once, by
	// the dates of the files.
	if first && len(unread) > 0 {
		l.publish(all, skipped, true)
	}
	done := make(map[*photo]bool, len(unread))
	for i, p := range unread {
		if ctx.Err() != nil {
			break
		}
		if m, ok := readFile(p.path); ok {
			p.taken, done[p] = m.taken, true
		}
		if (i+1)%saveEvery == 0 {
			l.writeIndex(all, unread, done)
		}
	}
	l.writeIndex(all, unread, done)
	if ctx.Err() != nil {
		return
	}
	l.publish(all, skipped, false)
	l.cache.sweep()
}

func readFile(path string) (meta, bool) {
	f, err := os.Open(path)
	if err != nil {
		return meta{}, false
	}
	defer f.Close()
	return readMeta(f), true
}

func (l *Library) readIndex() map[string]known {
	var index map[string]known
	if data, err := os.ReadFile(l.index); err == nil {
		_ = json.Unmarshal(data, &index) // a broken one is made again
	}
	return index
}

// writeIndex remembers the photos, except those not read yet.
func (l *Library) writeIndex(all, unread []*photo, done map[*photo]bool) {
	pending := make(map[*photo]bool, len(unread))
	for _, p := range unread {
		pending[p] = !done[p]
	}
	index := make(map[string]known, len(all))
	for _, p := range all {
		if !pending[p] && !p.cloud {
			index[p.path] = known{p.size, p.mod, p.taken}
		}
	}
	data, err := json.Marshal(index)
	if err == nil {
		err = atomicfile.Write(l.index, data)
	}
	if err != nil {
		l.log.Warn("the dates of the photos will be read again", "error", err)
	}
}

func (p *photo) date() time.Time {
	if p.taken.IsZero() {
		return p.mod
	}
	return p.taken
}

// publish makes the albums, one for each folder that holds photos.
func (l *Library) publish(all []*photo, skipped int, busy bool) {
	slices.SortFunc(all, func(a, b *photo) int {
		return cmp.Or(a.date().Compare(b.date()), strings.Compare(a.path, b.path))
	})
	byID := make(map[string]*photo, len(all))
	lists := map[string][]Photo{}
	albums := map[string]*Album{}
	latest := map[string]time.Time{}
	for _, p := range all {
		id := idOf(p.path, p.size, p.mod.UnixNano())
		copied := *p // the reading of the dates goes on
		byID[id] = &copied
		dir := filepath.Dir(p.path)
		key := idOf(dir)
		album := albums[key]
		if album == nil {
			album = &Album{ID: key, Name: albumName(p.root, dir)}
			albums[key] = album
		}
		album.Count++
		album.Cover, latest[key] = id, p.date() // the latest, the list being sorted
		lists[key] = append(lists[key], Photo{ID: id, Taken: p.date().Local().Format(takenForm)})
	}
	sorted := make([]Album, 0, len(albums))
	for _, a := range albums {
		sorted = append(sorted, *a)
	}
	slices.SortFunc(sorted, func(a, b Album) int {
		return cmp.Or(latest[b.ID].Compare(latest[a.ID]), strings.Compare(a.Name, b.Name))
	})
	sample := []string{}
	for _, i := range rand.Perm(len(all))[:min(len(all), sampleSize)] { //nolint:gosec // which photos the screensaver shows
		sample = append(sample, idOf(all[i].path, all[i].size, all[i].mod.UnixNano()))
	}
	status := StatusReady
	if len(all) == 0 {
		status = StatusEmpty
	}

	l.mu.Lock()
	l.byID, l.albums, l.lists = byID, sorted, lists
	l.state = State{Status: status, Revision: l.state.Revision + 1, Count: len(all), Skipped: skipped, Busy: busy, Sample: sample}
	if !busy {
		l.scanned = time.Now()
	}
	l.mu.Unlock()
	l.changed()
}

// albumName is the name of a folder, with those above it up to the chosen one.
func albumName(root, dir string) string {
	rest, err := filepath.Rel(root, dir)
	if err != nil || rest == "." {
		return cmp.Or(strings.Trim(filepath.Base(dir), `\/.`), root)
	}
	return strings.ReplaceAll(rest, string(filepath.Separator), " / ")
}
