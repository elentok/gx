package designs

import (
	"log/slog"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/wire"
)

// Drafts owns the New Design drafts: their routes, the startup sweep, their
// removal and their rows.
type Drafts struct {
	log *slog.Logger
	// drafts keeps the New Design drafts, which are not epics.
	drafts     *drafts.Store
	history    *drafthistory.Store
	projects   *projects.Registry
	events     *broker.Broker
	workspaces Workspaces
	// forkHookDir is the test-hook dir; empty turns the hooks off.
	forkHookDir string
}

func newDrafts(d Deps) *Drafts {
	history := d.History
	if history == nil {
		history = drafthistory.New(d.StateDir)
	}
	return &Drafts{
		log: d.Log, drafts: drafts.NewWith(d.StateDir, history), history: history,
		projects: d.Projects, events: d.Events, workspaces: d.Workspaces,
		forkHookDir: d.ForkHookDir,
	}
}

// Startup migrates draft names, sweeps empty drafts and drops their workspace
// membership. The server calls it once at start; New deletes nothing.
func (s *Drafts) Startup() {
	if err := s.drafts.MigrateNames(); err != nil && s.log != nil {
		s.log.Warn("design drafts: name migration failed", "err", err)
	}
	removed, err := s.drafts.SweepEmpty()
	if err != nil && s.log != nil {
		s.log.Warn("design drafts: sweep failed", "err", err)
	}
	s.dropDrafts(removed...)
}

// DraftExists reports whether a New Design draft with this id is stored.
func (s *Drafts) DraftExists(id string) bool {
	_, err := s.drafts.Get(id)
	return err == nil
}

// dropDrafts clears the workspace membership of deleted drafts and announces
// the changed rows once. Every path that deletes a draft goes through it, so
// none leaves a dead member or a stale row. A nil workspace store skips the
// membership.
func (s *Drafts) dropDrafts(ids ...string) {
	if len(ids) == 0 {
		return
	}
	if s.workspaces != nil {
		for _, id := range ids {
			if err := s.workspaces.Remove(drafts.MemberKey(id)); err != nil && s.log != nil {
				s.log.Warn("drop draft membership", "draft", id, "err", err)
			}
		}
	}
	publishDrafts(s.events)
}

// publishDrafts announces that the draft rows changed.
func publishDrafts(events *broker.Broker) {
	if events != nil {
		events.Publish(wire.EventDesignDraftsChanged, "")
	}
}

// DraftRows lists the drafts as snapshot rows, most recently edited first.
// workspace names the workspace of a member key; "" or an unknown key is Default.
func (s *Drafts) DraftRows(workspace func(key string) string) []wire.DesignDraftRow {
	items, err := s.drafts.List()
	if err != nil {
		if s.log != nil {
			s.log.Warn("list design drafts", "err", err)
		}
		return nil
	}
	rows := make([]wire.DesignDraftRow, 0, len(items))
	for _, it := range items {
		key := drafts.MemberKey(it.ID)
		rows = append(rows, wire.DesignDraftRow{
			ID: it.ID, Label: it.Label, Project: it.Project, Slug: it.Slug,
			EditedAt: it.EditedAt, Workspace: workspace(key), MemberKey: key,
		})
	}
	return rows
}
