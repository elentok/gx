package findtext

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/sessions/chattext"
	"github.com/elentok/gx/server/sessions/convrecord"
)

const lookupAge = 10 * time.Second

// Cache keeps what reading conversations costs between searches. The zero value
// is ready to use.
type Cache struct {
	// Now is the clock of the lookup's age; nil means time.Now.
	Now func() time.Time

	// building makes searches that arrive together share one lookup.
	building sync.Mutex
	last     *lookup

	mu    sync.Mutex
	texts map[string]*fileText
}

// lookup is what finds an item's conversation files.
type lookup struct {
	records []conversations.Record
	files   chattext.FileIndex
	built   time.Time
	pruned  atomic.Bool
}

// fileText is the written text of one conversation file, as it was at size and
// changed. Its lock keeps two searches from reading the file at once.
type fileText struct {
	mu      sync.Mutex
	read    bool
	size    int64
	changed time.Time
	texts   []string
}

func (c *Cache) lookup(conv *convrecord.Recorder, env []string, log *slog.Logger) (*lookup, error) {
	c.building.Lock()
	defer c.building.Unlock()
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	if c.last != nil && now().Sub(c.last.built) < lookupAge {
		return c.last, nil
	}
	built := now()
	files, err := chattext.ConversationFiles(conv, env, log)
	if err != nil {
		return nil, err
	}
	c.last = &lookup{records: chattext.ReadRecords(conv, log), files: files, built: built}
	return c.last, nil
}

// text is the written text of the file, read again once it changes. A file that
// cannot be read is warned of once and then holds nothing until it changes.
func (c *Cache) text(file conversationFile, log *slog.Logger) []string {
	c.mu.Lock()
	if c.texts == nil {
		c.texts = map[string]*fileText{}
	}
	kept := c.texts[file.path]
	if kept == nil {
		kept = &fileText{}
		c.texts[file.path] = kept
	}
	c.mu.Unlock()

	kept.mu.Lock()
	defer kept.mu.Unlock()
	info, err := os.Stat(file.path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Warn("find text: skip", "path", file.path, "err", err)
		}
		return nil
	}
	if kept.read && kept.size == info.Size() && kept.changed.Equal(info.ModTime()) {
		return kept.texts
	}
	texts, err := chattext.ReadWritten(file.kind, file.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		log.Warn("find text: skip", "path", file.path, "err", err)
		texts = nil
	}
	kept.read, kept.size, kept.changed, kept.texts = true, info.Size(), info.ModTime(), texts
	return texts
}

// prune drops the text of files outside used, once for each lookup.
func (c *Cache) prune(l *lookup, used map[string]bool) {
	if l.pruned.Swap(true) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for path := range c.texts {
		if !used[path] {
			delete(c.texts, path)
		}
	}
}
