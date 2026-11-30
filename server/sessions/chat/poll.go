package chat

import (
	"os"
	"sync"
	"time"

	"github.com/elentok/gx/server/wire"
)

// Poll publishes EventSessionChatChanged when the session's transcript
// size changes. It ticks only between SetActive(true) and SetActive(false), so
// an Idle or Exited session costs nothing.
type Poll struct {
	c    *Chat
	dir  string
	id   string
	mu   sync.Mutex
	stop chan struct{} // non-nil while ticking
	done chan struct{}
}

// NewPoll makes the poll of the session id whose state dir is dir.
func (c *Chat) NewPoll(dir, id string) *Poll {
	return &Poll{c: c, dir: dir, id: id}
}

func (p *Poll) SetActive(active bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case active && p.stop == nil:
		p.stop, p.done = make(chan struct{}), make(chan struct{})
		// The baseline is taken here, not at the first tick: the page loads the
		// chat when the turn starts, and growth after that load is news.
		go p.run(p.stop, p.done, p.mark())
	case !active && p.stop != nil:
		p.halt()
	}
}

func (p *Poll) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stop != nil {
		p.halt()
	}
}

// halt stops the ticking goroutine and waits for it. The caller holds p.mu.
func (p *Poll) halt() {
	close(p.stop)
	<-p.done
	p.stop, p.done = nil, nil
}

// WatchOutput takes the transcript baseline now and returns the watch to run. It
// publishes EventSessionChatChanged for each transcript change until window ends
// or the server stops. It is for a command that starts no turn, so no Poll sees
// its output.
func (c *Chat) WatchOutput(dir, id string, window time.Duration) func() {
	p := c.NewPoll(dir, id)
	mark := p.mark()
	return func() {
		expired := time.After(window)
		ticker := time.NewTicker(c.cfg.ChatPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-expired:
				return
			case <-c.src.Stopped():
				return
			case <-ticker.C:
				mark = p.publishChange(mark)
			}
		}
	}
}

// transcriptMark is the transcript as last seen; size is -1 when it cannot be read.
type transcriptMark struct {
	path string
	size int64
}

func (p *Poll) mark() transcriptMark {
	path := p.transcript()
	return transcriptMark{path, sizeOf(path)}
}

// sizeOf is the file's size, or -1 when it cannot be read.
func sizeOf(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return info.Size()
}

// publishChange publishes when the transcript differs from last, and returns
// what to compare with next.
func (p *Poll) publishChange(last transcriptMark) transcriptMark {
	// /clear starts a new conversation with a new transcript, so the path is
	// resolved every time. A moved path is a change the page must refetch for:
	// its last-message id belongs to the old file. A transcript that appears
	// is news too.
	cur := p.mark()
	// An unreadable file at the same path keeps the last size.
	if cur.path == last.path && (cur.size < 0 || cur.size == last.size) {
		return last
	}
	p.c.src.Publish(wire.EventSessionChatChanged, p.id)
	return cur
}

func (p *Poll) run(stop <-chan struct{}, done chan<- struct{}, mark transcriptMark) {
	defer close(done)
	ticker := time.NewTicker(p.c.cfg.ChatPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-p.c.src.Stopped():
			return
		case <-ticker.C:
		}
		// A stall is only time passing, so no status change reports it.
		p.c.src.NoteFailure(p.id)
		p.c.src.NoteCards(p.id)
		mark = p.publishChange(mark)
	}
}

func (p *Poll) transcript() string {
	meta, err := p.c.src.ReadMeta(p.dir)
	if err != nil || !p.c.src.HasChatReader(meta.Harness) {
		return ""
	}
	path, _, _ := p.c.Transcript(p.id, meta)
	return path
}
