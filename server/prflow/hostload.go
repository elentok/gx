package prflow

import (
	"path/filepath"
	"slices"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/tickets"
)

// LoadEpic reads project's epic from the store now, false when either is unknown.
func LoadEpic(projectDir func(string) (string, error), project, epic string) (tickets.Epic, bool) {
	dir, err := projectDir(project)
	if err != nil {
		return tickets.Epic{}, false
	}
	epics, err := tickets.LoadResolved(project, dir)
	if err != nil {
		return tickets.Epic{}, false
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return filepath.Base(e.Path) == epic })
	if i < 0 {
		return tickets.Epic{}, false
	}
	return epics[i], true
}

// Changed is CreateHost.Changed: re-read the store, then publish root's change.
func Changed(refresh func() error, publish func(Target), root queue.RootRef) error {
	if err := refresh(); err != nil {
		return err
	}
	publish(Target{Project: root.Project, Epic: root.Epic})
	return nil
}
