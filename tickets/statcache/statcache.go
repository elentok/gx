// Package statcache keeps one parsed value per file, keyed by mtime and size.
package statcache

import (
	"os"
	"sync"
	"time"
)

// statCacheRacy is how recent a file's mtime may be, relative to when it was
// cached, before the entry is not trusted: a same-size edit inside the
// filesystem's mtime granularity would otherwise look unchanged.
const statCacheRacy = 2 * time.Second

// StatCache keeps one parsed value per file, keyed by the file's mtime and
// size. clone copies what a value holds by reference, so no caller can change
// the cached one.
type StatCache[T any] struct {
	clone   func(T) T
	mu      sync.Mutex
	entries map[string]statCacheEntry[T]
}

type statCacheEntry[T any] struct {
	modTime  time.Time
	size     int64
	cachedAt time.Time
	value    T
}

// New builds an empty cache.
func New[T any](clone func(T) T) *StatCache[T] {
	return &StatCache[T]{clone: clone, entries: map[string]statCacheEntry[T]{}}
}

// Get returns the value of the file at path, skipping load when the file's
// mtime and size match the last call. The file stays the truth: any stat
// difference, or a file modified too close to the cache time, loads again, and
// a file that cannot be stat'ed loses its entry.
func (c *StatCache[T]) Get(path string, load func() T) T {
	info, statErr := os.Stat(path)
	if statErr != nil {
		c.mu.Lock()
		delete(c.entries, path)
		c.mu.Unlock()
		return load()
	}

	c.mu.Lock()
	entry, ok := c.entries[path]
	c.mu.Unlock()
	if ok && entry.size == info.Size() && entry.modTime.Equal(info.ModTime()) &&
		entry.cachedAt.Sub(entry.modTime) > statCacheRacy {
		return c.clone(entry.value)
	}

	value := load()
	c.mu.Lock()
	c.entries[path] = statCacheEntry[T]{
		modTime:  info.ModTime(),
		size:     info.Size(),
		cachedAt: time.Now(),
		value:    c.clone(value),
	}
	c.mu.Unlock()
	return value
}
