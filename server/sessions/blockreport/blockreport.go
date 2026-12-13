// Package blockreport reports a session that stays Blocked with no card to
// answer it, so that a prompt gx misses reaches the maintainer.
package blockreport

import (
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
)

// DefaultDelay is how long a block lasts before it is checked: long enough for
// the dialog to be drawn and for a person at the terminal to answer it.
const DefaultDelay = 5 * time.Second

// answeringSources are the card sources that answer a block. A ticket ask and a
// printed round answer a question, not the dialog on the screen.
var answeringSources = []string{wire.CardSourcePermission, wire.CardSourceClaudeDialog, wire.CardSourceCodex}

// Deps is what a Reporter reads and writes.
type Deps struct {
	// Delay is zero for DefaultDelay.
	Delay time.Duration
	Env   []string
	// LaunchEnv is the whole env of a launch in project, for the version probes;
	// nil means Env.
	LaunchEnv func(project string) []string
	Log       *slog.Logger
	Chat      *chat.Chat
	// Session finds a session or a Queue agent by its id.
	Session func(id string) (dir string, m chat.Meta, ok bool)
	// Released says whether the screen shows a dialog of the session that the
	// person chose to answer on screen.
	Released func(id string, rows []string) bool
	// Start runs a goroutine that ends when Stop closes.
	Start func(func())
	Stop  <-chan struct{}
	// File reports the block; nil turns reporting off.
	File func(recovery.UnreadableBlock) error
}

// Reporter checks each new block once. Its memory is the process's, so a block
// still open after a restart is checked again.
type Reporter struct {
	d  Deps
	mu sync.Mutex
	// open holds, per session in a block, the channel that ends its wait.
	open map[string]chan struct{}
}

// New builds a Reporter over d.
func New(d Deps) *Reporter {
	if d.Delay == 0 {
		d.Delay = DefaultDelay
	}
	return &Reporter{d: d, open: map[string]chan struct{}{}}
}

// Note records whether the session is Blocked now. The first Blocked note of a
// block starts its wait; the first other one ends the block. A nil Reporter
// ignores it.
func (r *Reporter) Note(id string, blocked bool) {
	if r == nil || r.d.File == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	over, open := r.open[id]
	switch {
	case blocked && !open:
		over = make(chan struct{})
		r.open[id] = over
		r.d.Start(func() {
			select {
			case <-time.After(r.d.Delay):
				r.check(id)
			case <-over:
			case <-r.d.Stop:
			}
		})
	case !blocked && open:
		close(over)
		delete(r.open, id)
	}
}

func (r *Reporter) check(id string) {
	dir, m, ok := r.d.Session(id)
	// A Codex turn error is Blocked with no prompt to answer.
	if !ok || m.Status.State != wire.SessionBlocked || m.Status.Kind == string(harness.BlockedError) {
		return
	}
	for _, card := range r.d.Chat.Cards(dir, m, chat.Snapshot{}) {
		if slices.Contains(answeringSources, card.Source) {
			return
		}
	}
	rows := r.screen(dir, id)
	if r.d.Released(id, rows) {
		return
	}
	err := r.d.File(recovery.UnreadableBlock{
		Session: id, Harness: m.Harness, Version: r.version(m.Harness, m.Project), Kind: m.Status.Kind, Rows: rows,
	})
	if err != nil {
		r.d.Log.Warn("file blocked prompt report", "session", id, "err", err)
	}
}

// screen is the session's screen, or no rows: the report is still worth filing.
func (r *Reporter) screen(dir, id string) []string {
	conn, err := holder.DialHolder(dir)
	if err == nil {
		var rows []string
		if rows, _, err = conn.Screen(0); err == nil {
			return rows
		}
	}
	r.d.Log.Warn("read screen for blocked prompt report", "session", id, "err", err)
	return nil
}

func (r *Reporter) version(name, project string) string {
	env := r.d.Env
	if r.d.LaunchEnv != nil {
		env = r.d.LaunchEnv(project)
	}
	switch agentrunner.Kind(name) {
	case harness.Claude:
		return harness.ClaudeVersion(env)
	case harness.Codex:
		return harness.CodexVersion(env)
	}
	return "unknown"
}
