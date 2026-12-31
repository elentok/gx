package rigs

import (
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// PRURL is the URL of the rig's PR 5.
const PRURL = "https://github.com/o/r/pull/5"

// OpenPR gives the fake gh a draft PR 5 whose head has one running check.
func (f *PRFlow) OpenPR() {
	f.GH.Update(func(s *ghfake.State) {
		s.PRs = append(s.PRs, ghfake.PR{Number: 5, URL: PRURL, Head: "epic-a", Base: "main", State: "OPEN", Draft: true, HeadSHA: "sha1", Mergeable: "MERGEABLE"})
		s.Checks = map[string][]ghfake.Check{"sha1": {{Name: "build", Status: "IN_PROGRESS", JobID: 1, RunID: 1, WorkflowID: 1}}}
	})
}

// ConflictingPR opens the PR with GitHub reporting mergeable, and stamps it on
// the epic.
func (f *PRFlow) ConflictingPR(t *testing.T, mergeable string) {
	t.Helper()
	f.OpenPR()
	f.GH.Update(func(s *ghfake.State) { s.PRs[0].Mergeable = mergeable })
	f.StampPR(t, 5, PRURL)
}

// CommitOn commits file on branch of the project repo and pushes it, leaving
// main checked out.
func (f *PRFlow) CommitOn(t *testing.T, branch, file, content string) {
	t.Helper()
	repo := f.Origin.Local
	servertest.RunGitIn(t, repo, "checkout", "-q", branch)
	testutil.WriteFile(t, repo, file, content)
	testutil.CommitAll(t, repo, "Write "+file)
	servertest.RunGitIn(t, repo, "push", "-q", "origin", branch)
	servertest.RunGitIn(t, repo, "checkout", "-q", "main")
}

// PRBranch gives the rig's epic a branch that writes epic.txt, on origin too,
// and moves trunk with a commit that writes trunkFile: "epic.txt" conflicts.
func (f *PRFlow) PRBranch(t *testing.T, trunkFile string) {
	t.Helper()
	servertest.RunGitIn(t, f.Origin.Local, "branch", "epic-a", "main")
	f.CommitOn(t, "epic-a", "epic.txt", "epic\n")
	f.CommitOn(t, "main", trunkFile, "trunk\n")
}

// AssertRebased checks origin's epic branch holds origin's trunk.
func (f *PRFlow) AssertRebased(t *testing.T) {
	t.Helper()
	testutil.GitOutput(t, f.Origin.Bare, "merge-base", "--is-ancestor", "main", "epic-a")
}

// MergeTickets is the merge tickets of the rig's epic.
func (f *PRFlow) MergeTickets() []tickets.Ticket {
	var out []tickets.Ticket
	for _, tk := range tickets.LoadEpicAt(f.EpicDir()).Tickets {
		if tk.Type == string(schema.TypeMerge) {
			out = append(out, tk)
		}
	}
	return out
}
