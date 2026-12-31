package cleanup

import (
	"cmp"
	"strings"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/wire/ops"
)

// handToken marks the token of a part the list did not tick, so the clean job
// knows that a request for it was ticked by hand. The row's token leaves it
// out: a verdict may change while the state does not.
const handToken = "hand-"

// namedToken follows handToken when the part's Lost text named commits. The job
// reads it from the request, since a fetch since the list changes what a new
// scan would name.
const namedToken = "named-"

// stampParts sets the state token of every part and row, and what each part
// would lose.
func stampParts(rows []ops.CleanupRow, scans []cleanupscan.WorktreeScan) {
	for i := range rows {
		tokens := []string{}
		for j := range rows[i].Parts {
			p := &rows[i].Parts[j]
			p.Token = partToken(p.Kind, p.Name, scans)
			tokens = append(tokens, p.Token)
			if !p.Ticked {
				prefix := handToken
				if !p.Untickable {
					var commits bool
					if p.Lost, commits = partLoss(p.Kind, p.Name, scans); commits {
						prefix += namedToken
					}
				}
				p.Token = prefix + p.Token
			}
		}
		rows[i].Token = cleanupscan.StateToken(tokens...)
	}
}

// partLoss is the work only removing the part drops, and whether that names
// commits. An archived epic can be brought back, so it loses nothing.
func partLoss(kind, name string, scans []cleanupscan.WorktreeScan) (string, bool) {
	if kind == ops.CleanupKindChat {
		return "The chat", false
	}
	for _, s := range scans {
		switch {
		case kind == ops.CleanupKindBranch && s.Branch == name && s.OnlyHere > 0:
			return count(s.OnlyHere, "commit"), true
		case kind == ops.CleanupKindWorktree && s.Path == name:
			lost := []string{}
			switch {
			case s.Problem == cleanupscan.ProblemUnreadable:
				lost = append(lost, "The files in an unreadable folder")
			case s.Problem != "" && !emptyRecord(s):
				lost = append(lost, "The files in a broken folder")
			case s.Dirty:
				lost = append(lost, "Uncommitted changes in "+count(s.DirtyFiles, "file"))
			}
			noBranch := s.Branch == "" && !s.HeadKept
			if noBranch {
				lost = append(lost, "Commits on no branch")
			}
			return strings.Join(lost, ", "), noBranch
		}
	}
	return "", false
}

// partToken is a part's state: its commit and uncommitted files. A chat and an
// epic have neither, so theirs only names them.
func partToken(kind, name string, scans []cleanupscan.WorktreeScan) string {
	commit, files := "", ""
	for _, s := range scans {
		switch {
		case kind == ops.CleanupKindWorktree && s.Path == name:
			commit, files = cmp.Or(s.Tip, s.Head), s.FilesToken
		case kind == ops.CleanupKindBranch && s.Branch == name:
			commit = s.Tip
		}
	}
	return cleanupscan.StateToken(kind, name, commit, files)
}
