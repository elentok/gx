package epics

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
)

// finishedOneOffs lists the done one-offs of e: archived ones by their
// completed_at stamp, and done ones the sweep has not moved yet by file mod
// time. A cancelled one-off carries no stamp and never counts.
func finishedOneOffs(project string, e tickets.Epic) []wire.FinishedEpic {
	epic := filepath.Base(e.Path)
	if !oneoff.IsOneOffsEpicName(epic) {
		return nil
	}
	var out []wire.FinishedEpic
	for _, t := range e.Tickets {
		at := t.CompletedAt
		if at.IsZero() {
			if epic != queue.OneOffsEpic || t.Status != string(schema.StatusDone) {
				continue
			}
			info, err := os.Stat(t.FilePath())
			if err != nil {
				continue
			}
			at = info.ModTime()
		}
		out = append(out, wire.FinishedEpic{
			Address: tickets.Address{Project: project, Epic: epic, ID: t.Identifier}.String(),
			Name:    t.Title, Project: project, OneOff: true, CompletedAt: at,
		})
	}
	return out
}

// RecentlyFinished lists the last limit completed loop epics, newest first. It
// reads the completed_at stamps of the last scan, so it needs no storage of its
// own and a restart rebuilds the same list. A map epic never counts.
func RecentlyFinished(cache *tickets.ProjectCache, storePath string, loaded map[string][]tickets.Epic, limit int) []wire.FinishedEpic {
	out := []wire.FinishedEpic{}
	// Builds the snapshot Name reads. On an error Name reads the disk.
	_, _ = cache.Dirs(storePath)
	for dir, epics := range loaded {
		project := cache.Name(dir)
		for _, e := range epics {
			if !e.HoldsLoopWork() || e.CompletedAt.IsZero() || oneoff.IsOneOffsEpicName(filepath.Base(e.Path)) {
				continue
			}
			f := wire.FinishedEpic{
				Address: queue.RootRef{Project: project, Epic: e.Name}.String(),
				Name:    e.Name, Project: project, Done: e.DoneCount(), Total: e.TotalCount(), CompletedAt: e.CompletedAt,
			}
			out = append(out, f)
		}
		for _, e := range epics {
			out = append(out, finishedOneOffs(project, e)...)
		}
	}
	slices.SortFunc(out, func(a, b wire.FinishedEpic) int {
		if c := b.CompletedAt.Compare(a.CompletedAt); c != 0 {
			return c
		}
		return strings.Compare(a.Address, b.Address)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
