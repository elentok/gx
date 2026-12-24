package rebasepanel

import (
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

// Sources is where For reads an epic's surroundings.
type Sources struct {
	// Dir is the project's ticket store, which holds the run log.
	Dir func(project string) (string, error)
	// Live is the progress of the running rebase; false when none runs.
	Live func(queue.RootRef) (rebaseprogress.RebaseProgress, bool)
	// OldBase lists the ids of the tickets still on the old base.
	OldBase func(queue.RootRef, tickets.Epic) []string
}

// For is Build for root's epic e. It is nil when the run log cannot be read.
func For(src Sources) func(queue.RootRef, tickets.Epic) *rebaseprogress.RebasePanel {
	return func(root queue.RootRef, e tickets.Epic) *rebaseprogress.RebasePanel {
		dir, err := src.Dir(root.Project)
		if err != nil {
			return nil
		}
		log, _, err := runlog.ReadEvents(dir, e.Name)
		if err != nil {
			return nil
		}
		in := Input{Epic: e.Name, Events: log, Push: e.RebasePush, Titles: map[string]string{}}
		if src.Live != nil {
			in.Live, _ = src.Live(root)
		}
		if src.OldBase != nil {
			in.OldBase = src.OldBase(root, e)
		}
		for _, t := range e.Tickets {
			id := t.DisplayNumber()
			in.Titles[id] = t.Title
			if !t.IsTerminal() {
				in.Open = append(in.Open, id)
			}
			if e.IsPaused(t) {
				in.Paused = append(in.Paused, id)
			}
			if len(e.UnresolvedBlockers(t)) > 0 {
				in.Blocked = append(in.Blocked, id)
			}
		}
		return Build(in)
	}
}
