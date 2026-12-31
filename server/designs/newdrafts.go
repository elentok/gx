package designs

import (
	"log/slog"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/designs/drafts"
	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/imagestore"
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

// Store is where the drafts are kept.
func (s *Drafts) Store() *drafts.Store { return s.drafts }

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

// startDraft is what Start needs from a draft before the map is written.
type startDraft struct {
	// files are the draft's images and files, in the draft's order.
	files     []newFile
	workspace string
	starred   bool
	existed   bool
}

// beforeStart reads a draft for a Start. A draft that is gone must not block
// Start: it brings no files and saves no history entry. The workspace is read
// whether or not the draft exists, and before afterStart drops the membership.
// An empty id does nothing.
func (s *Drafts) beforeStart(id, slug, idea string) startDraft {
	var out startDraft
	if id == "" {
		return out
	}
	if s.workspaces != nil {
		out.workspace = s.workspaces.Workspace(drafts.MemberKey(id))
		out.starred = s.workspaces.IsStarred(drafts.MemberKey(id))
	}
	d, err := s.drafts.Get(id)
	if err != nil {
		return out
	}
	out.existed = true
	for _, img := range d.Images {
		if p, _, ok := imagestore.FindAttachment(s.drafts.Dir(id), img); ok {
			out.files = append(out.files, newFile{path: p, id: img})
		}
	}
	// Saved before createMap: a Start that fails there keeps the draft and its
	// entry, and the retry is a repeat the history skips. A failed save is
	// logged and Start goes on.
	if err := s.drafts.SaveToHistoryAs(id, slug, idea); err != nil {
		s.log.Warn("save started draft to history", "draft", id, "err", err)
	}
	return out
}

// afterStart removes a draft once its map exists: the draft's files are
// copied into the map, so the draft goes. It records the start against addr
// only when the draft existed. An empty id does nothing.
func (s *Drafts) afterStart(id, addr string, existed bool) {
	if id == "" {
		return
	}
	if err := s.drafts.Delete(id); err != nil {
		s.log.Warn("delete started draft", "draft", id, "err", err)
	}
	s.dropDrafts(id)
	if existed {
		if err := s.drafts.RecordStart(id, addr); err != nil {
			s.log.Warn("record draft start", "draft", id, "err", err)
		}
	}
}

// setLastProject remembers the project of a Start whose map was written.
func (s *Drafts) setLastProject(project string) {
	if err := s.drafts.SetLastProject(project); err != nil {
		s.log.Warn("set last-used project", "project", project, "err", err)
	}
}

// publishDrafts announces that the draft rows changed.
func publishDrafts(events *broker.Broker) {
	if events != nil {
		events.Publish(wire.EventDesignDraftsChanged, "")
	}
}

// DraftRows lists the drafts as snapshot rows, most recently edited first.
// workspace names the workspace of a member key; "" or an unknown key is Default.
func (s *Drafts) DraftRows(workspace func(key string) string, starred func(key string) bool) []wire.DesignDraftRow {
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
			EditedAt: it.EditedAt, Workspace: workspace(key), MemberKey: key, Starred: starred(key),
		})
	}
	return rows
}
