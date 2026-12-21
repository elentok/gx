// Package answered finds the agent session a ticket restarts from once its
// latest question has an answer, caching by file stat.
package answered

import (
	"os"
	"sync"
	"sync/atomic"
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

// answeredCache holds AnsweredSession results by ticket path. A held Judge asks
// every claim pass, so a stat of the ticket and its run log replaces the parse
// and the log read; an edit of either changes the key.
var answeredCache sync.Map

// answeredComputes counts the parses behind AnsweredSession, for tests.
var answeredComputes atomic.Int64

// Session is the last agent session of a ticket whose latest question
// has an answer, "" for any other ticket. Call it before the claim: claiming
// clears the answered state.
func Session(t tickets.Ticket) string {
	key := answeredKey{ticket: stampOf(t.Path), log: stampOf(ticketlog.LogPath(t.Path))}
	if v, ok := answeredCache.Load(t.Path); ok {
		if e := v.(answeredEntry); e.key == key {
			return e.session
		}
	}
	session := computeAnsweredSession(t)
	answeredCache.Store(t.Path, answeredEntry{key: key, session: session})
	return session
}

func computeAnsweredSession(t tickets.Ticket) string {
	answeredComputes.Add(1)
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
