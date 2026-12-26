package twitch

import (
	"sync"
	"time"
)

const (
	cacheTime = time.Minute
	maxCached = 64 // pages
)

// cache keeps the lists that everybody sees, so that going back and forth between
// screens does not ask again. It is only read from within Service.ask: nothing is
// given without an account. Its zero value is ready.
type cache struct {
	mu    sync.Mutex
	pages map[string]cachedPage
}

type cachedPage struct {
	value   any
	expires time.Time
}

// cached returns what load gave less than cacheTime ago for the same key.
func cached[T any](c *cache, key string, load func() (T, error)) (T, error) {
	c.mu.Lock()
	page, ok := c.pages[key]
	c.mu.Unlock()
	if value, isT := page.value.(T); ok && isT && time.Now().Before(page.expires) {
		return value, nil
	}
	value, err := load() // not under the lock: it may be slow
	if err == nil {
		c.keep(key, value)
	}
	return value, err
}

func (c *cache) keep(key string, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, page := range c.pages {
		if !now.Before(page.expires) {
			delete(c.pages, k)
		}
	}
	if c.pages == nil || len(c.pages) >= maxCached {
		c.pages = map[string]cachedPage{}
	}
	c.pages[key] = cachedPage{value, now.Add(cacheTime)}
}
