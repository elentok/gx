package cleanup

import (
	"cmp"
	"slices"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
)

// sessionInside says whether s is inside path: its start folder or its linked
// worktree is that folder or below it.
func sessionInside(s wire.SessionInfo, path string) bool {
	return worktree.DirInside(s.Dir, path) || worktree.DirInside(s.LinkedWorktree, path)
}

// hidden says whether a live session hides row: one inside a worktree of it, or
// one of live. A session that is a ticked part of the row hides nothing.
func hidden(row ops.CleanupRow, sessions []wire.SessionInfo, live []string) bool {
	ticked := map[string]bool{}
	for _, part := range row.Parts {
		if part.Kind == ops.CleanupKindChat && part.Ticked {
			ticked[part.Name] = true
		}
	}
	for _, s := range sessions {
		if s.Status.State == wire.SessionExited || ticked[s.ID] {
			continue
		}
		if slices.Contains(live, s.ID) || slices.ContainsFunc(row.Parts, func(p ops.CleanupPart) bool {
			return p.Kind == ops.CleanupKindWorktree && sessionInside(s, p.Name)
		}) {
			return true
		}
	}
	return false
}

// judgeChat is when s was last used and what to do with it. The verdict is empty
// for a session that is still working.
func judgeChat(f rowFacts, s wire.SessionInfo) (since time.Time, verdict, reason string) {
	since = s.StatusChangedAt
	if since.IsZero() {
		since = s.RunStartedAt
	}
	switch {
	// Not IsActionable, which is always false for a Design session.
	case s.Actionable.Reason != "" || s.Status.State == wire.SessionBlocked:
		return since, ops.CleanupVerdictYourCall, "Waits for your answer"
	case f.starred(starKey(s)):
		return since, ops.CleanupVerdictYourCall, "Starred"
	case s.Status.State != wire.SessionExited && s.Status.State != wire.SessionIdle:
		return since, "", ""
	case dirtyWorktree(f.scans, s.LinkedWorktree):
		return since, ops.CleanupVerdictYourCall, "Linked worktree has uncommitted changes"
	case s.Status.State == wire.SessionExited:
		return since, ops.CleanupVerdictSafe, "Exited"
	}
	return since, ops.CleanupVerdictSafe, "Idle"
}

// chatRows are the Chat rows of f's project: its quiet chats and Design
// sessions, but for those in taken.
func chatRows(f rowFacts, taken map[string]bool) []ops.CleanupRow {
	rows := []ops.CleanupRow{}
	for _, s := range f.sessions {
		// Queue, Fix and Triage agents are gx's own runs, not the person's chats.
		if taken[s.ID] || s.Project != f.project || s.Queue || s.FixOf != "" || s.Flow == string(tickets.FlowTriage) {
			continue
		}
		since, verdict, reason := judgeChat(f, s)
		if verdict == "" || f.now.Sub(since) < quietAfter {
			continue
		}
		row := ops.CleanupRow{
			ID: f.project + ":" + ops.CleanupKindChat + ":" + s.ID, Project: f.project, Kind: ops.CleanupKindChat,
			Name: cmp.Or(s.Name, s.ID), Verdict: verdict, Reason: reason, QuietSince: since,
			Parts: []ops.CleanupPart{{Kind: ops.CleanupKindChat, Name: s.ID}},
		}
		if verdict == ops.CleanupVerdictSafe {
			tickAll(&row)
		}
		rows = append(rows, row)
	}
	return rows
}

// starKey is what a star on s is stored under: a Design's epic address, a
// chat's session id.
func starKey(s wire.SessionInfo) string {
	if s.Design {
		if a, err := tickets.ParseQueuedAddress(s.Ticket); err == nil {
			return a.Project + ":" + a.Epic
		}
	}
	return s.ID
}

// dirtyWorktree says whether the worktree at path has uncommitted changes.
func dirtyWorktree(scans []cleanupscan.WorktreeScan, path string) bool {
	for _, s := range scans {
		// Both ways, so that a worktree nested in another does not count for it.
		if s.Dirty && worktree.DirInside(path, s.Path) && worktree.DirInside(s.Path, path) {
			return true
		}
	}
	return false
}
