package ticketmigrate

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/elentok/gx/tickets"
)

// storeCacheRacy is how recent an epic's newest change may be, relative to its
// cached load, before the entry is not trusted: a change inside the
// filesystem's mtime granularity would otherwise look unchanged. It matches
// tickets.StatCache.
const storeCacheRacy = 2 * time.Second

// StoreCache is LoadStoreEpics for a reader that asks again and again. A live
// or archived epic is loaded once and reused until its folder, its "issues"
// folder or its entry file changes: gx replaces a ticket file atomically, which
// changes the "issues" folder time. The epics it returns share their tickets
// with the cache, so a caller must not change them.
type StoreCache struct {
	// load loads one epic; a test counts calls through it.
	load func(scratchDir, name string) tickets.Epic

	mu      sync.Mutex
	entries map[string]storeCacheEntry
}

type storeCacheEntry struct {
	key      epicKey
	cachedAt time.Time
	epic     tickets.Epic
}

// epicKey is what decides whether a cached epic is still current. A missing
// entry file or "issues" folder leaves its time zero.
type epicKey struct {
	dir, issues, entry time.Time
	entrySize          int64
}

func (k epicKey) newest() time.Time {
	newest := k.dir
	for _, t := range []time.Time{k.issues, k.entry} {
		if t.After(newest) {
			newest = t
		}
	}
	return newest
}

// NewStoreCache builds an empty cache.
func NewStoreCache() *StoreCache {
	return &StoreCache{load: tickets.LoadEpic, entries: map[string]storeCacheEntry{}}
}

func epicKeyOf(epicPath string) epicKey {
	var k epicKey
	if info, err := os.Stat(epicPath); err == nil {
		k.dir = info.ModTime()
	}
	if info, err := os.Stat(filepath.Join(epicPath, "issues")); err == nil {
		k.issues = info.ModTime()
	}
	if info, err := os.Stat(filepath.Join(epicPath, "ticket.md")); err == nil {
		k.entry, k.entrySize = info.ModTime(), info.Size()
	}
	return k
}

// Load returns what LoadStoreEpics returns. Aged-out epics are read each time.
func (c *StoreCache) Load(storePath string) ([]StoreEpic, error) {
	var seenMu sync.Mutex
	seen := map[string]storeCacheEntry{}
	out, err := walkStore(storePath, func(parent, name string) tickets.Epic {
		entry := c.epic(parent, name)
		seenMu.Lock()
		defer seenMu.Unlock()
		seen[filepath.Join(parent, name)] = entry
		return entry.epic
	})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.entries = seen // an epic that is gone loses its entry
	c.mu.Unlock()
	return out, nil
}

func (c *StoreCache) epic(parent, name string) storeCacheEntry {
	path := filepath.Join(parent, name)
	key := epicKeyOf(path)
	c.mu.Lock()
	prev, ok := c.entries[path]
	c.mu.Unlock()
	if ok && prev.key == key && prev.cachedAt.Sub(key.newest()) > storeCacheRacy {
		return prev
	}
	// Taken before the load, so a change during it never looks older than the entry.
	cachedAt := time.Now()
	return storeCacheEntry{key: key, cachedAt: cachedAt, epic: c.load(parent, name)}
}
