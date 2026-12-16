package followuplist

import (
	"os"
	"sync"
	"time"

	"github.com/elentok/gx/tickets/schema"
)

// racyWindow is how recent a file's mtime must be for its parse to be left out
// of the cache: a second write in the same clock tick could keep the same mtime
// and size, so a fresh file is read again until it has settled.
const racyWindow = 2 * time.Second

// parsed is shared by every Lister: the server builds a new one per request.
var parsed parseCache

// parseCache keeps one parsed ticket per file path. An entry is valid while the
// file's mtime and size are unchanged, so a Judge write that is newer than the
// index is still seen. The zero value is ready.
type parseCache struct {
	mu      sync.Mutex
	entries map[string]parseEntry
}

type parseEntry struct {
	mtime  time.Time
	size   int64
	ticket schema.Ticket
}

// parse is schema.ParseTicket(path), served from the cache while the file is
// unchanged. Errors are never cached.
func (c *parseCache) parse(path string) (schema.Ticket, error) {
	info, err := os.Stat(path)
	if err != nil {
		c.forget(path)
		return schema.ParseTicket(path)
	}
	c.mu.Lock()
	e, ok := c.entries[path]
	c.mu.Unlock()
	if ok && e.mtime.Equal(info.ModTime()) && e.size == info.Size() {
		return e.ticket, nil
	}
	tk, err := schema.ParseTicket(path)
	if err != nil || time.Since(info.ModTime()) < racyWindow {
		c.forget(path)
		return tk, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]parseEntry{}
	}
	c.entries[path] = parseEntry{mtime: info.ModTime(), size: info.Size(), ticket: tk}
	return tk, nil
}

func (c *parseCache) forget(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, path)
}
