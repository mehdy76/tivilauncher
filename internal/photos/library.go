package photos

import (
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
)

// Library knows the photos of the chosen folders, and the pictures listed lately.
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
	listed  [2]map[string]*photo // the latest ones first, see keep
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
		log: log, folders: cleaned(folders), index: filepath.Join(dir, "index.json"), changed: changed,
		cache: cache{dir: filepath.Join(dir, "small"), limit: cacheLimit}, gate: gate{free: workers},
		refresh: make(chan struct{}, 1), byID: map[string]*photo{}, listed: [2]map[string]*photo{{}, {}},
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

func idOf(parts ...any) string {
	sum := sha256.Sum256([]byte(fmt.Sprint(parts...)))
	return hex.EncodeToString(sum[:12])
}

func (l *Library) scan(ctx context.Context) {
	l.mu.Lock()
	first := l.scanned.IsZero()
	l.mu.Unlock()

	var files []file
	reached := false
	for _, root := range l.folders {
		var ok bool
		files, ok = walk(ctx, root, files)
		reached = reached || ok
	}
	if ctx.Err() != nil {
		return
	}
	if !reached {
		l.log.Warn("no photo folder answers")
		l.mu.Lock()
		l.state = State{Status: StatusUnreachable, Sample: []string{}}
		l.byID = map[string]*photo{}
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
	// The dates take long on a network share: what is there can show at once.
	if first && len(unread) > 0 {
		l.publish(all, false)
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
	l.publish(all, true)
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

// publish makes the photos known by their ids, and chooses those of the screensaver.
func (l *Library) publish(all []*photo, over bool) {
	byID := make(map[string]*photo, len(all))
	ids := make([]string, 0, len(all))
	for _, p := range all {
		id := idOf(p.path, p.size, p.mod.UnixNano())
		copied := *p // the reading of the dates goes on
		byID[id] = &copied
		ids = append(ids, id)
	}
	sample := []string{}
	for _, i := range rand.Perm(len(ids))[:min(len(ids), sampleSize)] { //nolint:gosec // which photos the screensaver shows
		sample = append(sample, ids[i])
	}
	status := StatusReady
	if len(all) == 0 {
		status = StatusEmpty
	}

	l.mu.Lock()
	l.byID, l.state = byID, State{Status: status, Sample: sample}
	if over {
		l.scanned = time.Now()
	}
	l.mu.Unlock()
	l.changed()
}
