package ticketmigrate

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/tickets"
)

// storeCacheRacy is how recent an epic's newest change may be, relative to its
// cached load, before the entry is not trusted: a change inside the
// filesystem's mtime granularity would otherwise look unchanged. It matches
// tickets.StatCache.
const storeCacheRacy = 2 * time.Second

const storeCacheWorkers = 8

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
	dirs, err := tickets.ProjectDirs(storePath)
	if err != nil {
		return nil, err
	}
	seen := map[string]storeCacheEntry{}
	var out []StoreEpic
	for _, dir := range dirs {
		project := tickets.ProjectName(dir)
		for _, archived := range []bool{false, true} {
			parent := dir
			if archived {
				parent = tickets.ArchiveDir(dir)
			}
			epics, err := c.loadParent(parent, seen)
			if err != nil {
				return nil, err
			}
			for _, e := range epics {
				out = append(out, StoreEpic{Project: project, Archived: archived, Epic: e})
			}
		}
		aged, err := tickets.AgedOutEpics(dir)
		if err != nil {
			return nil, err
		}
		for _, e := range aged {
			out = append(out, StoreEpic{Project: project, Epic: e})
		}
	}
	c.mu.Lock()
	c.entries = seen // an epic that is gone loses its entry
	c.mu.Unlock()
	return out, nil
}

// loadParent loads the epics under parent in directory order, the way
// tickets.Load does, and records each in seen.
func (c *StoreCache) loadParent(parent string, seen map[string]storeCacheEntry) ([]tickets.Epic, error) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			names = append(names, entry.Name())
		}
	}
	epics := make([]tickets.Epic, len(names))
	got := make([]storeCacheEntry, len(names))
	var wg sync.WaitGroup
	sem := make(chan struct{}, storeCacheWorkers)
	for i, name := range names {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			got[i] = c.epic(parent, name)
			epics[i] = got[i].epic
		}()
	}
	wg.Wait()
	for i, name := range names {
		seen[filepath.Join(parent, name)] = got[i]
	}
	return epics, nil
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
