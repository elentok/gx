package workspaces

import (
	"cmp"
	"strings"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/archivekey"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
)

// Directory is what the membership rules and placement need from the server:
// the epic behind a `project:epic` key, whether it is a Design, and the sessions.
type Directory interface {
	// DesignExists reports whether a Design exists, given its `project:epic` key.
	DesignExists(key string) bool
	// SliceDesign answers the Design key whose Slice list holds the epic key.
	SliceDesign(key string) (string, bool)
	// DesignSlices lists the epic keys of a Design's Slices, in order.
	DesignSlices(design string) []string
	// DraftExists reports whether a New Design draft with this id exists.
	DraftExists(id string) bool
	// ChatDraftExists reports whether a chat draft with this id exists.
	ChatDraftExists(id string) bool
	Epic(key string) (tickets.Epic, bool)
	Sessions() []wire.SessionInfo
	// RootQueued reports whether any ticket of the `project:epic` root is queued.
	RootQueued(key string) bool
	// StopSession ends a session.
	StopSession(id string) error
}

// joinable refuses every key but a Design, an epic or a plain chat.
func (s *Store) joinable(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return ReasonBlankKey
	}
	dir := s.dir()
	switch kind, id := ClassifyDraftKey(key); kind {
	case DesignDraft:
		if !dir.DraftExists(id) {
			return ReasonUnknownKey
		}
		return nil
	case ChatDraft:
		if !dir.ChatDraftExists(id) {
			return ReasonUnknownKey
		}
		return nil
	}
	if _, name, ok := tickets.ParseEpicAddress(key); ok {
		if name == tickets.FollowUpsEpic || name == tickets.ArchivedFollowUpsEpic || oneoff.IsOneOffsEpicName(name) {
			return ReasonNotJoinable
		}
		e, ok := dir.Epic(key)
		switch {
		case !ok:
			return ReasonUnknownKey
		case oneoff.IsOneOffEpic(e):
			return ReasonNotJoinable
		}
		return nil
	}
	for _, si := range dir.Sessions() {
		if si.ID != key {
			continue
		}
		switch {
		case inOneOffs(si) || si.FixOf != "":
			return ReasonNotJoinable
		case si.Queue || si.Design:
			return ReasonFollowsEpic
		}
		return nil
	}
	return ReasonUnknownKey
}

func inOneOffs(si wire.SessionInfo) bool {
	a, err := tickets.ParseQueuedAddress(si.Ticket)
	return err == nil && oneoff.IsOneOffsEpicName(a.Epic)
}

// Place says where each session sits. Rules stay here; the web only renders.
func (s *Store) Place(sessions []wire.SessionInfo) []wire.SessionPlacement {
	out := make([]wire.SessionPlacement, 0, len(sessions))
	for _, si := range sessions {
		// A judge session has no placement: the sidebar shows it as a judge row.
		if s.isJudge(si) {
			continue
		}
		out = append(out, s.place(si))
	}
	return out
}

// isJudge reports whether the session works a ticket of the judge type.
func (s *Store) isJudge(si wire.SessionInfo) bool {
	if !si.Queue {
		return false
	}
	a, err := tickets.ParseQueuedAddress(si.Ticket)
	if err != nil || a.ID == "" {
		return false
	}
	e, ok := s.dir().Epic(a.Project + ":" + a.Epic)
	if !ok {
		return false
	}
	for _, t := range e.Tickets {
		if t.Identifier == a.ID || t.Identifier == tickets.PadID(a.ID) {
			return t.Type == string(schema.TypeJudge)
		}
	}
	return false
}

// WorkspaceOfSession is the workspace a session's work belongs in: a chat's
// own, or the one holding the Design or epic a Design, Queue or Fix session
// serves. Unknown ids and sessions that sit under Other answer Default.
func (s *Store) WorkspaceOfSession(id string) string {
	for _, si := range s.dir().Sessions() {
		if si.ID != id {
			continue
		}
		switch p := s.place(si); p.Kind {
		case wire.PlacementChat:
			return p.Workspace
		case wire.PlacementEpic:
			return s.Workspace(p.Epic)
		}
		break
	}
	return DefaultName
}

func (s *Store) place(si wire.SessionInfo) wire.SessionPlacement {
	// A Triage session has no ticket and belongs to no workspace: it sits under Other.
	if si.Flow == string(tickets.FlowTriage) {
		return wire.SessionPlacement{Session: si.ID, Kind: wire.PlacementOther}
	}
	if !si.Design && !si.Queue && si.FixOf == "" {
		return wire.SessionPlacement{Session: si.ID, Kind: wire.PlacementChat, Workspace: s.Workspace(si.ID), Starred: s.IsStarred(si.ID)}
	}
	other := wire.SessionPlacement{Session: si.ID, Kind: wire.PlacementOther}
	addr := cmp.Or(si.FixOf, si.Ticket)
	// An archived epic's agents match no sidebar row, so they show nowhere. Test
	// this before parsing: an archive key must not fall to Other.
	if archivekey.Is(addr) {
		return wire.SessionPlacement{Session: si.ID, Kind: wire.PlacementEpic, Epic: archivekey.Epic(addr)}
	}
	// A project-level Fix agent has a bare project name here, which does not parse.
	a, err := tickets.ParseQueuedAddress(addr)
	if err != nil || oneoff.IsOneOffsEpicName(a.Epic) {
		return other
	}
	epic := a.Project + ":" + a.Epic
	dir := s.dir()
	if e, ok := dir.Epic(epic); ok && oneoff.IsOneOffEpic(e) {
		return other
	}
	if design, ok := dir.SliceDesign(epic); ok {
		epic = design
	}
	return wire.SessionPlacement{Session: si.ID, Kind: wire.PlacementEpic, Epic: epic}
}
