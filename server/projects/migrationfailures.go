package projects

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/migratefail"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/wire/migrationstate"
	"github.com/elentok/gx/tickets"
	"github.com/fsnotify/fsnotify"
)

// Failures reads the saved failed migrations of the projects now in the ticket
// store. The CLI writes the record, so each call reads the file.
func (m *Migrator) Failures() []migrationstate.MigrationFailure {
	dirs, err := tickets.ProjectDirs(m.cfg().TicketStore)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(dirs))
	dirOf := make(map[string]string, len(dirs))
	for _, d := range dirs {
		name := tickets.ProjectName(d)
		names = append(names, name)
		dirOf[name] = d
	}
	recorded, err := migratefail.Read(m.cfg().StateDir, names)
	if err != nil {
		m.log.Warn("read migration failures", "err", err)
		return nil
	}
	out := make([]migrationstate.MigrationFailure, 0, len(recorded))
	for _, f := range recorded {
		out = append(out, migrationstate.MigrationFailure{Project: f.Project, Error: f.Error, RetryCommand: "gx tickets migrate '" + strings.ReplaceAll(dirOf[f.Project], "'", `'\''`) + "'"})
	}
	return out
}

// failuresBackstop is how often the record file is checked with no event.
const failuresBackstop = 5 * time.Second

// KeepFailuresWatched announces a change to the record file until ctx ends. It
// watches the state directory, not the file, because the writers replace the
// file by rename. The baseline is no file and the first check follows the
// watch, so no write goes unseen; a record that already exists costs one
// harmless event. A backstop tick covers a lost or late file event.
func (m *Migrator) KeepFailuresWatched(ctx context.Context) {
	// Without a watch (a build with no cgo on macOS) the backstop alone follows the file.
	var events <-chan fsnotify.Event
	w, err := index.NewDirWatch(m.cfg().StateDir)
	if err != nil {
		m.log.Warn("migration failure watch unavailable, checking every few seconds", "err", err)
	} else {
		defer w.Close()
		events = w.Events
	}
	tick := time.NewTicker(failuresBackstop)
	defer tick.Stop()
	m.watchFailures(ctx, events, tick.C)
}

// watchFailures announces when the record file's identity changes. It compares
// the file's stat, not its bytes: every write replaces the file by rename, and a
// write followed by a write back to the same bytes is still a change.
func (m *Migrator) watchFailures(ctx context.Context, events <-chan fsnotify.Event, tick <-chan time.Time) {
	stateDir := m.cfg().StateDir
	var last os.FileInfo
	announce := func() {
		cur, err := os.Stat(migratefail.Path(stateDir))
		if err != nil {
			cur = nil
		}
		if sameFailuresFile(cur, last) {
			return
		}
		last = cur
		m.back.FailuresChanged()
	}
	announce()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick:
			announce()
		case ev := <-events:
			// FSEvents names the directory itself when it dropped events.
			switch filepath.Base(ev.Name) {
			case migratefail.FileName, filepath.Base(stateDir):
				announce()
			}
		}
	}
}

func sameFailuresFile(a, b os.FileInfo) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return os.SameFile(a, b) && a.ModTime().Equal(b.ModTime()) && a.Size() == b.Size()
}
