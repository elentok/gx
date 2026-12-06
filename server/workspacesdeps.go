package server

import (
	"fmt"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// workspacesDirectory answers the workspace store's lookups from the index and the sessions.
type workspacesDirectory struct{ s *Server }

// workspacesWithNeedsYou lists the workspaces with each one's Needs-you count,
// and the total of every Needs-you card (One-off cards included).
func (s *Server) workspacesWithNeedsYou() ([]wire.Workspace, int) {
	ws := s.workspaces.Listed()
	perWorkspace, total := s.epics.NeedsYouCounts()
	for i := range ws {
		ws[i].NeedsYou = perWorkspace[ws[i].Name]
	}
	return ws, total
}

// Epic finds the epic behind a `project:epic` key.
func (d workspacesDirectory) Epic(key string) (tickets.Epic, bool) {
	project, name, ok := tickets.ParseEpicAddress(key)
	if !ok {
		return tickets.Epic{}, false
	}
	_, epics, ok := d.s.idx.ProjectEpics(project)
	if !ok {
		return tickets.Epic{}, false
	}
	for _, e := range epics {
		if e.Name == name {
			return e, true
		}
	}
	return tickets.Epic{}, false
}

// DesignExists reports whether key is a map epic: a Design.
func (d workspacesDirectory) DesignExists(key string) bool {
	e, ok := d.Epic(key)
	return ok && e.IsMap
}

// sliceIndex is the Slice index over the live epics of key's project.
func (d workspacesDirectory) sliceIndex(key string) (*sliceslist.Index, string, bool) {
	project, name, ok := tickets.ParseEpicAddress(key)
	if !ok {
		return nil, "", false
	}
	_, epics, ok := d.s.idx.ProjectEpics(project)
	if !ok {
		return nil, "", false
	}
	return tickets.SliceIndex(epics, nil), name, true
}

// SliceDesign answers the `project:design` key of the Design whose Slice list holds key.
func (d workspacesDirectory) SliceDesign(key string) (string, bool) {
	ix, name, ok := d.sliceIndex(key)
	if !ok {
		return "", false
	}
	project, _, _ := tickets.ParseEpicAddress(key)
	if c, ok := ix.DesignOf(name); ok && !c.Archived {
		return project + ":" + c.Design, true
	}
	if design, ok := ix.Unlisted(name); ok {
		return project + ":" + design, true
	}
	return "", false
}

// DesignSlices lists the `project:epic` keys of the Design's Slices in order.
func (d workspacesDirectory) DesignSlices(design string) []string {
	ix, name, ok := d.sliceIndex(design)
	if !ok {
		return nil
	}
	project, _, _ := tickets.ParseEpicAddress(design)
	var out []string
	for _, e := range ix.All(name) {
		out = append(out, project+":"+e.Epic)
	}
	if len(out) == 0 {
		out = append(out, project+":"+sliceslist.FirstEpic(name))
	}
	return out
}

// DraftExists reports whether a New Design draft with this id is stored.
func (d workspacesDirectory) DraftExists(id string) bool {
	return d.s.designs.Drafts.DraftExists(id)
}

// ChatDraftExists reports whether a chat draft with this id is stored.
func (d workspacesDirectory) ChatDraftExists(id string) bool {
	return d.s.chatDrafts.Exists(id)
}

func (d workspacesDirectory) RootQueued(key string) bool {
	root, err := queue.ParseRootRef(key)
	return err == nil && d.s.queue.RootQueued(root)
}

func (d workspacesDirectory) StopSession(id string) error {
	// Only Hold and Archive stop through here, and neither may be undone.
	res, err := d.s.sessions.Stopper.StopSessionNoResume(wire.SessionRequest{ID: id})
	if err != nil {
		return err
	}
	if res.Refused {
		return fmt.Errorf("stop session %s: %s", id, res.Message)
	}
	return nil
}

func (d workspacesDirectory) Sessions() []wire.SessionInfo {
	list, _ := d.s.queue.ListSessionsWithQueue()
	return list
}
