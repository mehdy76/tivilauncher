package photos

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"tivilauncher/internal/atomicfile"
)

const (
	cacheLimit = 400 << 20
	// The cache is looked at again after this many new pictures.
	sweepEvery = 500
)

// cache keeps the small pictures, made once.
type cache struct {
	dir   string
	limit int64

	mu   sync.Mutex
	made int
}

func (c *cache) path(id string) string { return filepath.Join(c.dir, id+".jpg") }

func (c *cache) load(id string) ([]byte, bool) {
	path := c.path(id)
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	// Those still looked at are the last ones to go.
	if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return data, true
}

func (c *cache) keep(id string, data []byte) error {
	if err := atomicfile.Write(c.path(id), data); err != nil {
		return err
	}
	c.mu.Lock()
	c.made++
	sweep := c.made%sweepEvery == 0
	c.mu.Unlock()
	if sweep {
		c.sweep()
	}
	return nil
}

// sweep removes the pictures used the longest ago, until the cache is small enough.
func (c *cache) sweep() {
	c.mu.Lock()
	defer c.mu.Unlock()
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	var files []fs.FileInfo
	var total int64
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			files, total = append(files, info), total+info.Size()
		}
	}
	if total <= c.limit {
		return
	}
	slices.SortFunc(files, func(a, b fs.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, info := range files {
		// Some room, not to sweep at every picture.
		if total <= c.limit*9/10 {
			return
		}
		if os.Remove(filepath.Join(c.dir, info.Name())) == nil {
			total -= info.Size()
		}
	}
}

// gate lets a few pictures be made at a time, the last asked first: after moving
// fast through a long list, what shows now does not wait for what has gone by.
type gate struct {
	mu      sync.Mutex
	free    int
	waiting []chan struct{}
}

func (g *gate) enter() {
	g.mu.Lock()
	if g.free > 0 {
		g.free--
		g.mu.Unlock()
		return
	}
	turn := make(chan struct{})
	g.waiting = append(g.waiting, turn)
	g.mu.Unlock()
	<-turn
}

func (g *gate) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if n := len(g.waiting); n > 0 {
		close(g.waiting[n-1])
		g.waiting = g.waiting[:n-1]
		return
	}
	g.free++
}
