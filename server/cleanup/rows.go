package cleanup

import (
	"fmt"
	"strings"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// quietAfter is how long work must be untouched before the list shows it.
const quietAfter = 7 * 24 * time.Hour

const (
	prototypePrefix = "prototype/"
	atticPrefix     = "ralph-loop/attic/"
)

const usedRecently = "Used in the last 7 days"

// rowFacts is what one project's rows are made of.
type rowFacts struct {
	project string
	// trunk is never scanned, so it has no row; it is named in reasons.
	trunk string
	scans []cleanupscan.WorktreeScan
	// sessions are those of every project: any of them can be inside a folder.
	sessions []wire.SessionInfo
	starred  func(key string) bool
	now      time.Time
	// owners take the scans of an epic; epicRows are the listed epics' rows.
	owners   epicOwners
	epicRows []*epicRow
}

// buildRows turns f into the rows of the cleanup list.
func buildRows(f rowFacts) []ops.CleanupRow {
	project, trunk, scans, now := f.project, f.trunk, f.scans, f.now
	// A rebase or bisect detaches HEAD, so the branch it holds comes as a second
	// scan. The two make one row.
	held := map[string]cleanupscan.WorktreeScan{} // by the holding worktree's path
	for _, s := range scans {
		if s.HeldBy != "" {
			held[s.HeldBy] = s
		}
	}
	rows := []ops.CleanupRow{}
	for _, s := range scans {
		if s.HeldBy != "" {
			continue
		}
		branch := s
		if h, ok := held[s.Path]; ok && s.Path != "" {
			branch = h
			if h.QuietSince.After(s.QuietSince) {
				s.QuietSince = h.QuietSince
			}
		}
		if s.Main || s.Locked {
			continue
		}
		if owner := f.owners.of(branch); owner != nil {
			if owner.row != nil {
				owner.row.addParts(trunk, s, branch, now)
			}
			continue
		}
		if now.Sub(s.QuietSince) < quietAfter {
			continue
		}
		if row := buildRow(project, trunk, s, branch); !hidden(row, f.sessions, nil) {
			rows = append(rows, row)
		}
	}
	// inEpic marks the sessions a listed epic row holds: they get no row of
	// their own.
	inEpic := map[string]bool{}
	for _, row := range f.epicRows {
		row.addSessions(f)
		row.Parts = append(row.Parts, ops.CleanupPart{Kind: ops.CleanupKindEpic, Name: row.Name})
		row.tick()
		if hidden(row.CleanupRow, f.sessions, row.live) {
			continue
		}
		rows = append(rows, row.CleanupRow)
		for _, p := range row.Parts {
			if p.Kind == ops.CleanupKindChat {
				inEpic[p.Name] = true
			}
		}
	}
	return append(rows, chatRows(f, inEpic)...)
}

// scanParts are what the scan s can remove: its worktree and its branch.
func scanParts(s, branch cleanupscan.WorktreeScan) []ops.CleanupPart {
	parts := []ops.CleanupPart{}
	if s.Path != "" {
		parts = append(parts, ops.CleanupPart{Kind: ops.CleanupKindWorktree, Name: s.Path})
	}
	if branch.Branch != "" {
		parts = append(parts, ops.CleanupPart{Kind: ops.CleanupKindBranch, Name: branch.Branch})
	}
	return parts
}

// buildRow makes the row of s. branch is the scan that holds the branch facts:
// s itself, or the branch a detached s is rebasing or bisecting.
func buildRow(project, trunk string, s, branch cleanupscan.WorktreeScan) ops.CleanupRow {
	row := ops.CleanupRow{Project: project, Kind: ops.CleanupKindBranch, Name: branch.Branch,
		Parts: scanParts(s, branch), QuietSince: s.QuietSince}
	if s.Path != "" {
		row.Kind = ops.CleanupKindWorktree
		if row.Name == "" {
			row.Name = s.Path
		}
	}
	row.ID = project + ":" + row.Kind + ":" + row.Name

	switch {
	case s.Problem == cleanupscan.ProblemUnreadable:
		row.Verdict, row.Reason = ops.CleanupVerdictUnclear, "Cannot be read: "+s.ProblemDetail
	case s.Problem == cleanupscan.ProblemBroken:
		brokenRow(&row, trunk, s)
	case s.InProgress != "":
		row.Verdict, row.Reason = ops.CleanupVerdictUnclear, "A rebase, merge or bisect is in progress"
	case s.Dirty:
		row.Verdict, row.Reason = ops.CleanupVerdictUnclear, "Uncommitted changes in "+count(s.DirtyFiles, "file")
	case branch.Branch == "" && s.HeadKept:
		row.Verdict, row.Reason = ops.CleanupVerdictSafe, "Detached, its commit is on a branch"
		tickAll(&row)
	case branch.Branch == "":
		row.Verdict, row.Reason = ops.CleanupVerdictUnclear, "Its commit is on no branch"
	default:
		verdict, reason := branchVerdict(trunk, s)
		row.Verdict, row.Reason = verdict, reason
		switch {
		case verdict == ops.CleanupVerdictSafe:
			tickAll(&row)
		case s.Path != "":
			// The clean worktree can go; its branch stays and is not a part.
			row.Verdict, row.Reason, row.Parts = ops.CleanupVerdictSafe, "Clean", row.Parts[:1]
			tickAll(&row)
		}
	}
	return row
}

// brokenRow judges a worktree record with no checkout behind it. Only the
// record and an empty folder are safe; the branch follows its own rule.
func brokenRow(row *ops.CleanupRow, trunk string, s cleanupscan.WorktreeScan) {
	switch s.Folder {
	case cleanupscan.FolderGone:
		row.Reason = "Folder is gone"
	case cleanupscan.FolderEmpty:
		row.Reason = "Folder is empty"
	default:
		row.Verdict, row.Reason = ops.CleanupVerdictUnclear, "Folder holds files"
		return
	}
	row.Verdict = ops.CleanupVerdictSafe
	tickAll(row)
	if s.Branch == "" {
		return
	}
	if verdict, reason := branchVerdict(trunk, s); verdict != ops.CleanupVerdictSafe {
		last := &row.Parts[len(row.Parts)-1]
		last.Ticked, last.Stays = false, reason
	}
}

// branchVerdict judges a branch by where else its work is.
func branchVerdict(trunk string, s cleanupscan.WorktreeScan) (verdict, reason string) {
	switch {
	case s.DeleteMode != cleanupscan.DeleteNone:
		return ops.CleanupVerdictSafe, "Merged into " + trunk
	// Before origin: a start over sets work aside even when it was pushed.
	case strings.HasPrefix(s.Branch, atticPrefix):
		return ops.CleanupVerdictYourCall, "Set aside by a start over, only on this Mac"
	case s.OnOrigin:
		return ops.CleanupVerdictSafe, "Origin has every commit"
	case strings.HasPrefix(s.Branch, prototypePrefix):
		return ops.CleanupVerdictYourCall, "Prototype, only on this Mac"
	}
	return ops.CleanupVerdictUnclear, count(s.OnlyHere, "commit") + " only on this Mac"
}

func tickAll(row *ops.CleanupRow) {
	for i := range row.Parts {
		row.Parts[i].Ticked = true
	}
}

func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}
