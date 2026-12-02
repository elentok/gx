package projects

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/migratefail"
	"github.com/elentok/gx/server/index"
	"github.com/elentok/gx/server/wire/migrationstate"
	"github.com/elentok/gx/tickets"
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

// KeepFailuresWatched announces a change to the record file until ctx ends. It
// watches the state directory, not the file, because the writers replace the
// file by rename. The baseline is an empty file and the first read follows the
// watch, so no write goes unseen; a record that already exists costs one
// harmless event.
func (m *Migrator) KeepFailuresWatched(ctx context.Context) {
	stateDir := m.cfg().StateDir
	w, err := index.NewDirWatch(stateDir)
	if err != nil {
		m.log.Warn("migration failure watch unavailable, no live updates", "err", err)
		return
	}
	defer w.Close()
	var last []byte
	announce := func() {
		cur, _ := os.ReadFile(migratefail.Path(stateDir))
		if !bytes.Equal(cur, last) {
			last = cur
			m.back.FailuresChanged()
		}
	}
	announce()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-w.Events:
			// FSEvents names the directory itself when it dropped events.
			switch filepath.Base(ev.Name) {
			case migratefail.FileName, filepath.Base(stateDir):
				announce()
			}
		}
	}
}
