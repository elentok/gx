package deps

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/testutil"
)

// ticketChain is a feature branch F with tickets A (cut from F) and B (cut from
// A), each in its own worktree. Trunk then moved; F2 is F's rebased tip.
type ticketChain struct {
	r        TicketRebase
	repo     string
	rebased  []string
	stragged map[string]error // id -> the error of its own failed rebase
}

func newTicketChain(t *testing.T, conflictInA bool) *ticketChain {
	t.Helper()
	repo := testutil.TempRepo(t)
	gitOut := func(dir string, args ...string) string { return testutil.GitOutput(t, dir, args...) }
	gitOut(repo, "checkout", "-b", "feat")
	testutil.WriteFile(t, repo, "f.txt", "f\n")
	testutil.CommitAll(t, repo, "feature")
	featOld := gitOut(repo, "rev-parse", "HEAD")

	add := func(id, base, file string) TicketBranch {
		dir := filepath.Join(t.TempDir(), "wt"+id)
		gitOut(repo, "worktree", "add", "-b", "t"+id, dir, base)
		testutil.WriteFile(t, dir, file, id+"\n")
		testutil.CommitAll(t, dir, "ticket "+id)
		return TicketBranch{ID: id, Dir: dir, Tip: gitOut(dir, "rev-parse", "HEAD")}
	}
	aFile := "a.txt"
	if conflictInA {
		aFile = "shared.txt"
	}
	a := add("A", "feat", aFile)
	b := add("B", "tA", "b.txt")
	b.Parent = "A"

	gitOut(repo, "checkout", "main")
	testutil.WriteFile(t, repo, "shared.txt", "main\n")
	testutil.CommitAll(t, repo, "advance main")
	gitOut(repo, "checkout", "-b", "feat2")
	gitOut(repo, "cherry-pick", featOld)

	c := &ticketChain{repo: repo, stragged: map[string]error{}}
	c.r = TicketRebase{
		FeatureOld: featOld, FeatureNew: gitOut(repo, "rev-parse", "HEAD"),
		Tickets: []TicketBranch{b, a}, // out of chain order on purpose
		Resolve: func(TicketBranch) error { return errors.New("no agent") },
		Rebased: func(tb TicketBranch, _ string) error { c.rebased = append(c.rebased, tb.ID); return nil },
		Straggler: func(tb TicketBranch, cause error) error {
			c.stragged[tb.ID] = cause
			return nil
		},
	}
	return c
}

func (c *ticketChain) tip(t *testing.T, id string) string {
	t.Helper()
	return testutil.GitOutput(t, c.repo, "rev-parse", "t"+id)
}

func (c *ticketChain) isOnFeature(t *testing.T, id string) bool {
	t.Helper()
	ok, err := git.IsAncestor(c.repo, c.r.FeatureNew, "t"+id)
	return err == nil && ok
}

func TestRebaseTicketBranches_ChainOrderWithMarkerTips(t *testing.T) {
	t.Parallel()
	c := newTicketChain(t, false)
	if err := RebaseTicketBranches(c.r); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c.rebased, []string{"A", "B"}) {
		t.Errorf("rebased = %v, want A then B", c.rebased)
	}
	if !c.isOnFeature(t, "A") || !c.isOnFeature(t, "B") {
		t.Error("tickets not on the new feature tip")
	}
	// B holds A's new tip and only its own commit above it.
	if got := testutil.GitOutput(t, c.repo, "rev-list", "--count", "tA..tB"); got != "1" {
		t.Errorf("commits of B above A = %s, want 1 (the old A commit was replayed)", got)
	}
	if len(c.stragged) != 0 {
		t.Errorf("stragglers = %v, want none", c.stragged)
	}
	// A second run leaves them alone.
	c.rebased = nil
	tipB := c.tip(t, "B")
	if err := RebaseTicketBranches(c.r); err != nil {
		t.Fatal(err)
	}
	if len(c.rebased) != 0 || c.tip(t, "B") != tipB {
		t.Errorf("second run rebased %v, want none", c.rebased)
	}
}

func TestRebaseTicketBranches_WaitingTicketAndItsDependentStay(t *testing.T) {
	t.Parallel()
	c := newTicketChain(t, false)
	c.r.Tickets[1].Waiting = true // A
	tipA, tipB := c.tip(t, "A"), c.tip(t, "B")
	if err := RebaseTicketBranches(c.r); err != nil {
		t.Fatal(err)
	}
	if c.tip(t, "A") != tipA || c.tip(t, "B") != tipB {
		t.Error("a waiting ticket or its dependent moved")
	}
	if cause, ok := c.stragged["B"]; !ok || cause != nil || len(c.stragged) != 1 {
		t.Errorf("stragglers = %v, want only B, not restored", c.stragged)
	}
}

func TestRebaseTicketBranches_ConflictResolvedInTheTicketWorktree(t *testing.T) {
	t.Parallel()
	c := newTicketChain(t, true)
	var ranIn string
	c.r.Resolve = func(tb TicketBranch) error {
		ranIn = tb.Dir
		testutil.ResolveRebaseConflict(t, tb.Dir)
		return nil
	}
	if err := RebaseTicketBranches(c.r); err != nil {
		t.Fatal(err)
	}
	if ranIn != c.r.Tickets[1].Dir {
		t.Errorf("agent ran in %q, want A's worktree", ranIn)
	}
	if !slices.Equal(c.rebased, []string{"A", "B"}) || !c.isOnFeature(t, "B") {
		t.Errorf("rebased = %v, want both on the new tip", c.rebased)
	}
}

func TestRebaseTicketBranches_AgentFailureRestoresOnlyThatBranch(t *testing.T) {
	t.Parallel()
	c := newTicketChain(t, true)
	tipA, tipB := c.tip(t, "A"), c.tip(t, "B")
	if err := RebaseTicketBranches(c.r); err != nil {
		t.Fatal(err)
	}
	if c.tip(t, "A") != tipA || c.tip(t, "B") != tipB {
		t.Error("A or its dependent B is not at its old tip")
	}
	if got := testutil.GitOutput(t, c.r.Tickets[1].Dir, "status", "--porcelain"); got != "" {
		t.Errorf("A worktree dirty: %q", got)
	}
	if rebasing, _ := history.RebaseInProgress(c.r.Tickets[1].Dir); rebasing {
		t.Error("a rebase is left half done")
	}
	if cause, ok := c.stragged["A"]; !ok || cause == nil || !strings.Contains(cause.Error(), "no agent") {
		t.Errorf("A = %v, want its rebase error", c.stragged)
	}
	if cause, ok := c.stragged["B"]; !ok || cause != nil {
		t.Errorf("B = %v, want a straggler that was not rebased itself", c.stragged)
	}
}
