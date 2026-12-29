// Package answered finds the agent session a ticket restarts from once its
// latest question has an answer, cached by file stat for callers that ask often.
package answered

import (
	"os"
	"sync"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// fileStamp is the change check of one file: a stat, not a read.
type fileStamp struct {
	mtime  time.Time
	size   int64
	exists bool
}

func stampOf(path string) fileStamp {
	fi, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{mtime: fi.ModTime(), size: fi.Size(), exists: true}
}

type answeredKey struct{ ticket, log fileStamp }

type answeredEntry struct {
	key     answeredKey
	session string
}

const defaultCap = 4096

// Cache holds Session results by ticket path, the empty ones too: most tickets
// have no answered question. A held Judge asks every claim pass, so a stat of
// the ticket and its run log replaces the parse and the log read; an edit of
// either changes the key. The zero value is ready to use.
type Cache struct {
	mu      sync.Mutex
	entries map[string]answeredEntry
	// cap is the most entries held; zero means defaultCap.
	cap int
	// compute replaces computeSession; only tests set it.
	compute func(tickets.Ticket) string
}

// Session is the package function Session, cached.
func (c *Cache) Session(t tickets.Ticket) string {
	key := answeredKey{ticket: stampOf(t.Path), log: stampOf(ticketlog.LogPath(t.Path))}
	c.mu.Lock()
	e, ok := c.entries[t.Path]
	c.mu.Unlock()
	if ok && e.key == key {
		return e.session
	}
	compute := c.compute
	if compute == nil {
		compute = Session
	}
	session := compute(t)
	c.store(t.Path, answeredEntry{key: key, session: session})
	return session
}

func (c *Cache) store(path string, e answeredEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]answeredEntry{}
	}
	limit := c.cap
	if limit == 0 {
		limit = defaultCap
	}
	if _, held := c.entries[path]; !held && len(c.entries) >= limit {
		clear(c.entries)
	}
	c.entries[path] = e
}

// Session is the last agent session of a ticket whose latest question
// has an answer, "" for any other ticket. Call it before the claim: claiming
// clears the answered state.
func Session(t tickets.Ticket) string {
	st, err := schema.ParseTicket(t.Path)
	if err != nil || len(st.SessionIDs) == 0 {
		return ""
	}
	evs, err := ticketlog.ReadLog(t.Path)
	if err != nil || !ticketlog.Answered(st.Status, evs) {
		return ""
	}
	return st.SessionIDs[len(st.SessionIDs)-1]
}
