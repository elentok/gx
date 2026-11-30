package tickets

import (
	"os"
	"sync"
	"time"
)

// statCacheRacy is how recent a file's mtime may be, relative to when it was
// cached, before the entry is not trusted: a same-size edit inside the
// filesystem's mtime granularity would otherwise look unchanged.
const statCacheRacy = 2 * time.Second

// statCache keeps one parsed value per file, keyed by the file's mtime and
// size. clone copies what a value holds by reference, so no caller can change
// the cached one.
type statCache[T any] struct {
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

func newStatCache[T any](clone func(T) T) *statCache[T] {
	return &statCache[T]{clone: clone, entries: map[string]statCacheEntry[T]{}}
}

// get returns the value of the file at path, skipping load when the file's
// mtime and size match the last call. The file stays the truth: any stat
// difference, or a file modified too close to the cache time, loads again.
func (c *statCache[T]) get(path string, load func() T) T {
	info, statErr := os.Stat(path)
	if statErr != nil {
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
