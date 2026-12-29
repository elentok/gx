package cleanup

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/wire/ops"
)

var rowsNow = time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)

// describeRows renders each row as "kind name verdict reason | part...", where a
// ticked part has "+" and an unticked one "-" with why it stays.
func describeRows(rows []ops.CleanupRow) string {
	out := []string{}
	for _, r := range rows {
		s := fmt.Sprintf("%s %s %s %q |", r.Kind, r.Name, r.Verdict, r.Reason)
		for _, p := range r.Parts {
			mark := "-"
			if p.Ticked {
				mark = "+"
			}
			s += " " + mark + p.Kind + ":" + p.Name
			if p.Stays != "" {
				s += "(" + p.Stays + ")"
			}
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

func TestBuildRows_Verdicts(t *testing.T) {
	t.Parallel()
	old := rowsNow.Add(-30 * 24 * time.Hour)
	merged := cleanupscan.DeleteSafe
	type scan = cleanupscan.WorktreeScan
	cases := []struct {
		name  string
		scans []scan
		want  string
	}{
		{"merged branch", []scan{{Branch: "b", DeleteMode: merged}},
			`branch b safe "Merged into main" | +branch:b`},
		{"merged branch with a clean worktree", []scan{{Branch: "b", Path: "/w", DeleteMode: merged}},
			`worktree b safe "Merged into main" | +worktree:/w +branch:b`},
		{"origin has the branch", []scan{{Branch: "b", OnOrigin: true}},
			`branch b safe "Origin has every commit" | +branch:b`},
		{"origin has the branch with a clean worktree", []scan{{Branch: "b", Path: "/w", OnOrigin: true}},
			`worktree b safe "Origin has every commit" | +worktree:/w +branch:b`},
		{"clean worktree of an unmerged branch", []scan{{Branch: "b", Path: "/w", OnlyHere: 2}},
			`worktree b safe "Clean" | +worktree:/w`},
		{"clean worktree of a prototype", []scan{{Branch: "prototype/x", Path: "/w", OnlyHere: 1}},
			`worktree prototype/x safe "Clean" | +worktree:/w`},
		{"clean worktree of an attic branch on origin", []scan{{Branch: "ralph-loop/attic/x", Path: "/w", OnOrigin: true}},
			`worktree ralph-loop/attic/x safe "Clean" | +worktree:/w`},
		{"prototype only on this Mac", []scan{{Branch: "prototype/x", OnlyHere: 1}},
			`branch prototype/x your-call "Prototype, only on this Mac" | -branch:prototype/x`},
		{"attic branch", []scan{{Branch: "ralph-loop/attic/x", OnOrigin: true}},
			`branch ralph-loop/attic/x your-call "Set aside by a start over, only on this Mac" | -branch:ralph-loop/attic/x`},
		{"merged attic branch", []scan{{Branch: "ralph-loop/attic/x", DeleteMode: merged}},
			`branch ralph-loop/attic/x safe "Merged into main" | +branch:ralph-loop/attic/x`},
		{"other branch only on this Mac", []scan{{Branch: "b", OnlyHere: 3}},
			`branch b unclear "3 commits only on this Mac" | -branch:b`},
		{"dirty worktree of a merged branch", []scan{{Branch: "b", Path: "/w", DeleteMode: merged, Dirty: true, DirtyFiles: 2}},
			`worktree b unclear "Uncommitted changes in 2 files" | -worktree:/w -branch:b`},
		{"gone folder of a merged branch", []scan{{Branch: "b", Path: "/w", DeleteMode: merged, Problem: cleanupscan.ProblemBroken, Folder: cleanupscan.FolderGone}},
			`worktree b safe "Folder is gone" | +worktree:/w +branch:b`},
		{"empty folder of an unmerged branch", []scan{{Branch: "b", Path: "/w", OnlyHere: 1, Problem: cleanupscan.ProblemBroken, Folder: cleanupscan.FolderEmpty}},
			`worktree b safe "Folder is empty" | +worktree:/w -branch:b(1 commit only on this Mac)`},
		{"broken record with files", []scan{{Branch: "b", Path: "/w", DeleteMode: merged, Problem: cleanupscan.ProblemBroken, Folder: cleanupscan.FolderHasFiles}},
			`worktree b unclear "Folder holds files" | -worktree:/w -branch:b`},
		{"unreadable status", []scan{{Branch: "b", Path: "/w", Problem: cleanupscan.ProblemUnreadable, ProblemDetail: "fatal: bad index"}},
			`worktree b unclear "Cannot be read: fatal: bad index" | -worktree:/w -branch:b`},
		{"detached on a branch", []scan{{Path: "/w", Kind: "detached", HeadKept: true}},
			`worktree /w safe "Detached, its commit is on a branch" | +worktree:/w`},
		{"detached on no branch", []scan{{Path: "/w", Kind: "detached"}},
			`worktree /w unclear "Its commit is on no branch" | -worktree:/w`},
		{"dirty detached", []scan{{Path: "/w", Kind: "detached", HeadKept: true, Dirty: true, DirtyFiles: 1}},
			`worktree /w unclear "Uncommitted changes in 1 file" | -worktree:/w`},
		{"rebase in progress", []scan{{Path: "/w", Kind: "detached", HeadKept: true, InProgress: "rebase", Dirty: true}},
			`worktree /w unclear "A rebase, merge or bisect is in progress" | -worktree:/w`},
		{"branch held by a rebasing worktree", []scan{
			{Branch: "b", HeldBy: "/w", InProgress: "rebase", DeleteMode: merged},
			{Path: "/w", Kind: "detached", InProgress: "rebase", InProgressBranch: "b"},
		}, `worktree b unclear "A rebase, merge or bisect is in progress" | -worktree:/w -branch:b`},
		{"main checkout and its branch", []scan{{Branch: "b", Path: "/repo", Main: true, DeleteMode: merged}}, ""},
		{"branch held by the main checkout", []scan{
			{Branch: "b", HeldBy: "/repo", InProgress: "rebase"},
			{Path: "/repo", Kind: "detached", Main: true, InProgress: "rebase", InProgressBranch: "b"},
		}, ""},
		{"locked record", []scan{{Branch: "b", Path: "/w", Locked: true, DeleteMode: merged}}, ""},
		{"branch held by a locked record", []scan{
			{Branch: "b", HeldBy: "/w", InProgress: "bisect"},
			{Path: "/w", Kind: "detached", Locked: true, InProgress: "bisect", InProgressBranch: "b"},
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			for i := range c.scans {
				c.scans[i].QuietSince = old
			}
			if got := describeRows(buildRows(rowFacts{project: "p", trunk: "main", scans: c.scans, now: rowsNow})); got != c.want {
				t.Errorf("rows =\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

func TestBuildRows_ListsWorkQuietForSevenDays(t *testing.T) {
	t.Parallel()
	week := 7 * 24 * time.Hour
	rows := buildRows(rowFacts{project: "p", trunk: "main", now: rowsNow, scans: []cleanupscan.WorktreeScan{
		{Branch: "exactly", OnOrigin: true, QuietSince: rowsNow.Add(-week)},
		{Branch: "under", OnOrigin: true, QuietSince: rowsNow.Add(-week + time.Second)},
	}})
	if len(rows) != 1 || rows[0].Name != "exactly" || rows[0].Project != "p" || rows[0].ID != "p:branch:exactly" {
		t.Errorf("rows = %+v, want only exactly", rows)
	}
}
