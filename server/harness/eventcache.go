package harness

import (
	"os"
	"sync"
	"time"

	"github.com/elentok/gx/ralphloop/runlog"
)

// eventCache keeps one parsed run log per file path, shared by every Labeler of
// a Harness. An entry is valid while the file's mtime and size are unchanged;
// an append changes the size, so it always invalidates. The zero value is ready.
type eventCache struct {
	mu      sync.Mutex
	entries map[string]eventEntry
}

type eventEntry struct {
	mtime  time.Time
	size   int64
	events []runlog.Event
}

// read is the epic's parsed run-log events, nil when missing or unreadable. The
// returned slice is shared: callers must treat it as read-only.
func (c *eventCache) read(dir, epic string) []runlog.Event {
	path := runlog.RunLogPath(dir, epic)
	info, err := os.Stat(path)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		delete(c.entries, path)
		return nil
	}
	if e, ok := c.entries[path]; ok && e.mtime.Equal(info.ModTime()) && e.size == info.Size() {
		return e.events
	}
	evs, _, err := runlog.ReadEvents(dir, epic)
	if err != nil {
		delete(c.entries, path)
		return nil
	}
	if c.entries == nil {
		c.entries = map[string]eventEntry{}
	}
	c.entries[path] = eventEntry{mtime: info.ModTime(), size: info.Size(), events: evs}
	return evs
}
