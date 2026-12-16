package merge_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// Large: a merge by hand could leave a dependent blocked, which needs a real git merge and the scheduler.
func TestHandMerged_PlainGitMergeReleasesAnOnMergedDependent(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	commitOnBranch(t, repo, "blocker")
	writeCompleteEpic(t, store, "blocker")
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	launched := make(chan *servertest.Turn, 1)
	h.OnTurn(func(p *servertest.Turn) {
		commitWork(t, p, "dep")
		launched <- p
	})
	if res, err := h.Client.Queue.Add(context.Background(), "proj:dep/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}

	select {
	case p := <-launched:
		t.Fatalf("dependent launched before the blocker merged: %+v", p)
	case <-time.After(500 * time.Millisecond):
	}
	runGitIn(t, repo, "merge", "-q", "--ff-only", "blocker")

	select {
	case <-launched:
	case <-time.After(10 * time.Second):
		t.Fatal("dependent never launched after the hand merge")
	}
	if md := servertest.ReadFile(t, filepath.Join(store, "proj", "blocker", "ticket.md")); !strings.Contains(md, "merged_at:") {
		t.Errorf("blocker has no merged_at:\n%s", md)
	}
	if body := servertest.ReadFile(t, filepath.Join(store, "proj", "dep", "issues", "01-d.md")); !strings.Contains(body, "resolved_base: main@") {
		t.Errorf("dependent not based on trunk:\n%s", body)
	}
}

// twoSliceRig is a running on-done server with auto-ff-merge off over a Design
// of two Slices: "first" is complete on its branch, and the queued ticket of
// "second" waits for it. launched gets that ticket's turn.
func twoSliceRig(t *testing.T) (h *servertest.Harness, store, repo string, launched chan *servertest.Turn) {
	t.Helper()
	store, repo = t.TempDir(), testutil.TempRepo(t)
	commitOnBranch(t, repo, "first")
	writeCompleteEpic(t, store, "first")
	servertest.WriteTicketWith(t, store, "proj", "second", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "second", "first")
	rigs.WriteSlicedDesign(t, store, "proj", "first", "second")
	if err := servertest.WriteProjectRepo(store, "proj", repo, `,"landing":"on-done"`); err != nil {
		t.Fatal(err)
	}
	h = servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	launched = make(chan *servertest.Turn, 1)
	h.OnTurn(func(p *servertest.Turn) {
		commitWork(t, p, "second")
		launched <- p
	})
	if res, err := h.Client.Queue.Add(context.Background(), "proj:second/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	return h, store, repo, launched
}

// assertSecondSliceReleased waits for the held ticket to launch and checks the
// merge stamp on "first" and the base of "second".
func assertSecondSliceReleased(t *testing.T, store string, launched <-chan *servertest.Turn) {
	t.Helper()
	select {
	case <-launched:
	case <-time.After(10 * time.Second):
		t.Fatal("second Slice never launched after the first merged")
	}
	if md := servertest.ReadFile(t, filepath.Join(store, "proj", "first", "ticket.md")); !strings.Contains(md, "merged_at:") {
		t.Errorf("first Slice has no merged_at:\n%s", md)
	}
	if body := servertest.ReadFile(t, filepath.Join(store, "proj", "second", "issues", "01-d.md")); !strings.Contains(body, "resolved_base: main@") {
		t.Errorf("second Slice not based on trunk:\n%s", body)
	}
}

// Large: a merge by hand of a slice could leave the next one blocked, which needs a real git merge and the scheduler.
func TestHandMerged_PlainGitMergeOfASliceReleasesTheNextUnderOnDone(t *testing.T) {
	t.Parallel()
	_, store, repo, launched := twoSliceRig(t)

	select {
	case p := <-launched:
		t.Fatalf("second Slice launched before the first merged: %+v", p)
	case <-time.After(500 * time.Millisecond): // negative wait: a release would launch within a few polls
	}
	runGitIn(t, repo, "merge", "-q", "--ff-only", "first")

	assertSecondSliceReleased(t, store, launched)
}

func TestEpicMergeOfASliceReleasesTheNext(t *testing.T) {
	t.Parallel()
	h, store, _, launched := twoSliceRig(t)
	detail, err := h.Client.Reads.EpicDetail(context.Background(), "proj:second")
	if err != nil || len(detail.Blockers) != 1 || detail.Blockers[0].Name != "first" {
		t.Fatalf("second Slice blockers = %+v, %v, want first", detail.Blockers, err)
	}

	if res, err := h.Client.Tickets.EpicMerge(context.Background(), "proj:first"); err != nil || !res.Merged {
		t.Fatalf("merge: %+v, %v", res, err)
	}

	assertSecondSliceReleased(t, store, launched)
}

func TestHandMerged_AFollowUpsUnqueuedSourceEpicIsStampedWhenMergedByHand(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	commitOnBranch(t, repo, "source")
	writeCompleteEpic(t, store, "source")
	servertest.WriteTicketWith(t, store, "proj", tickets.FollowUpsEpic, "01", "waiting", servertest.TicketOpts{SourceEpics: []string{"proj:source"}})
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })

	runGitIn(t, repo, "merge", "-q", "--ff-only", "source")

	waitUntil(t, "the source epic to get merged_at", func() bool {
		return strings.Contains(servertest.ReadFile(t, filepath.Join(store, "proj", "source", "ticket.md")), "merged_at:")
	})
}

// Large: a paused root merged by hand could stay queued, which needs a real git merge and the scheduler.
func TestHandMerged_PausedRootMergedByHandIsDequeuedWithEpicMerged(t *testing.T) {
	t.Parallel()
	chat, count := chatRecorder(t)
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(f *schedFixture, p *servertest.Turn, _ string) {
		commitFiles(t, p, "a.txt")
		testutil.WriteFile(t, f.Repo, "a.txt", "local")
	}, chat)
	f.PauseRoot(t)

	if err := os.Remove(filepath.Join(f.Repo, "a.txt")); err != nil {
		t.Fatal(err)
	}
	f.Git(t, "merge", "-q", "--ff-only", schedEpic)

	waitUntil(t, "the root to leave the queue", func() bool {
		q, err := f.H.Client.Queue.Items(context.Background())
		return err == nil && !slices.ContainsFunc(q, func(e wire.QueueItem) bool { return e.Address == "proj:"+schedEpic+"/01" })
	})
	f.AssertStamps(t, true)
	if got := waitForChat(count, epicMergedText); got != 1 {
		t.Errorf("epic merged sent %d times, want once", got)
	}
	if got := count("1 ticket merged in "); got != 1 {
		t.Errorf("the merged totals line sent %d times, want once", got)
	}
}

func TestHandMerged_AnEpicWithAPRIsNotStampedByItsBranchBeingMerged(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	writeCompleteEpic(t, store, "prepic")
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "prepic")
	if err := epicstamp.StampEpicFields(filepath.Join(store, "proj", "prepic"), map[string]any{"pr_number": 5, "pr_url": "https://github.com/o/r/pull/5"}); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	var mu sync.Mutex
	probed := false
	h.Server.Reconciler().SetMergedProbe(func(_, ancestor, _ string) (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		probed = probed || ancestor == "refs/heads/prepic"
		return true, nil
	})
	// The probe says merged for any epic; the dependent makes prepic eligible, so only the PR guard holds it back.
	time.Sleep(500 * time.Millisecond) // negative wait: a stamp would land within a few polls
	mu.Lock()
	defer mu.Unlock()
	if probed {
		t.Error("a PR epic was probed for a hand merge")
	}
	if md := servertest.ReadFile(t, filepath.Join(store, "proj", "prepic", "ticket.md")); strings.Contains(md, "merged_at:") {
		t.Errorf("PR epic stamped merged_at:\n%s", md)
	}
}

func TestHandMerged_StampsLinesFromTheEpicsTrailerCommits(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	runGitIn(t, repo, "checkout", "-q", "-b", "blocker")
	testutil.WriteFile(t, repo, "a.txt", "1\n2\n3\n4\n5\n")
	testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: blocker/01")
	testutil.WriteFile(t, repo, "README.md", "changed\n")
	testutil.CommitAll(t, repo, "other epic's work\n\nRalph-Loop-Ticket: elsewhere/01")
	runGitIn(t, repo, "checkout", "-q", "main")
	writeCompleteEpic(t, store, "blocker")
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	runGitIn(t, repo, "merge", "-q", "--ff-only", "blocker")

	waitUntil(t, "merged_at", func() bool {
		return !tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "blocker")).MergedAt.IsZero()
	})
	md := tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "blocker"))
	if md.LinesAdded == nil || *md.LinesAdded != 5 || md.LinesRemoved == nil || *md.LinesRemoved != 0 {
		t.Errorf("lines = %v/%v, want 5/0", md.LinesAdded, md.LinesRemoved)
	}
}

func TestHandMerged_StampsLinesOfARenamedEpic(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	runGitIn(t, repo, "checkout", "-q", "-b", "blocker")
	testutil.WriteFile(t, repo, "a.txt", "1\n2\n3\n4\n5\n")
	testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: oldname/01")
	runGitIn(t, repo, "checkout", "-q", "main")
	writeCompleteEpic(t, store, "blocker")
	if err := epicstamp.OverwriteEpicFields(filepath.Join(store, "proj", "blocker"), map[string]any{"branch_name": "oldname"}); err != nil {
		t.Fatal(err)
	}
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	runGitIn(t, repo, "merge", "-q", "--ff-only", "blocker")

	waitUntil(t, "merged_at", func() bool {
		return !tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "blocker")).MergedAt.IsZero()
	})
	md := tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "blocker"))
	if md.LinesAdded == nil || *md.LinesAdded != 5 {
		t.Errorf("lines added = %v, want 5", md.LinesAdded)
	}
}

// handMergedOnly builds epic "blocker" on the single branch `branch` (no branch
// is named after the folder), hand-merges it and returns the stamped epic.
// setup runs before the server starts, to point the epic at that branch.
func handMergedOnly(t *testing.T, branch string, setup func(store string)) tickets.Epic {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	runGitIn(t, repo, "checkout", "-q", "-b", branch)
	testutil.WriteFile(t, repo, "a.txt", "1\n2\n3\n4\n5\n")
	testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: blocker/01")
	runGitIn(t, repo, "checkout", "-q", "main")
	writeCompleteEpic(t, store, "blocker")
	setup(store)
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	runGitIn(t, repo, "merge", "-q", "--ff-only", branch)

	dir := filepath.Join(store, "proj", "blocker")
	waitUntil(t, "merged_at", func() bool { return !tickets.LoadEpicTicketMD(dir).MergedAt.IsZero() })
	return tickets.LoadEpicTicketMD(dir)
}

func TestHandMerged_EpicOnItsListedBranchIsStamped(t *testing.T) {
	t.Parallel()
	md := handMergedOnly(t, "listed-branch", func(store string) {
		testutil.WriteFile(t, filepath.Join(store, "proj", "map"), "ticket.md",
			"---\nkind: map\nslices:\n  - epic: blocker\n    branch: listed-branch\n---\n")
	})
	if md.LinesAdded == nil || *md.LinesAdded != 5 {
		t.Errorf("lines added = %v, want 5", md.LinesAdded)
	}
}

func TestHandMerged_EpicOnItsBranchNameIsStamped(t *testing.T) {
	t.Parallel()
	md := handMergedOnly(t, "oldname", func(store string) {
		if err := epicstamp.OverwriteEpicFields(filepath.Join(store, "proj", "blocker"), map[string]any{"branch_name": "oldname"}); err != nil {
			t.Fatal(err)
		}
	})
	if md.LinesAdded == nil || *md.LinesAdded != 5 {
		t.Errorf("lines added = %v, want 5", md.LinesAdded)
	}
}

func revParse(t *testing.T, repo string) string {
	t.Helper()
	sha, err := git.RevParse(repo, "refs/heads/main")
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

// trailerBranch creates branch off main with one commit per trailer and returns to main.
func trailerBranch(t *testing.T, repo, branch string, trailers ...string) {
	t.Helper()
	runGitIn(t, repo, "checkout", "-q", "-b", branch, "main")
	for i, tr := range trailers {
		testutil.WriteFile(t, repo, branch+strings.Repeat("x", i)+".txt", "x\n")
		testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: "+tr)
	}
	runGitIn(t, repo, "checkout", "-q", "main")
}

// handMergeRange hand-merges the branches with mergeArgs and returns main before and after plus the stored blocker epic.
func handMergeRange(t *testing.T, store, repo string, epics []string, mergeArgs ...string) (before, after string, got map[string]tickets.Epic) {
	t.Helper()
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	before = revParse(t, repo)
	runGitIn(t, repo, mergeArgs...)
	after = revParse(t, repo)
	got = map[string]tickets.Epic{}
	for _, name := range epics {
		dir := filepath.Join(store, "proj", name)
		waitUntil(t, name+" merged_at", func() bool { return !tickets.LoadEpicTicketMD(dir).MergedAt.IsZero() })
		got[name] = tickets.LoadEpicTicketMD(dir)
	}
	return before, after, got
}

func TestHandMerged_FastForwardStampsTheReflogRange(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	trailerBranch(t, repo, "blocker", "blocker/01", "blocker/02")
	writeCompleteEpic(t, store, "blocker")
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	before, after, got := handMergeRange(t, store, repo, []string{"blocker"}, "merge", "-q", "--ff-only", "blocker")
	if e := got["blocker"]; e.RangeBase != before || e.RangeTip != after {
		t.Errorf("range = %q..%q, want %q..%q", e.RangeBase, e.RangeTip, before, after)
	}
}

func TestHandMerged_NoFFMergeCommitMatches(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	trailerBranch(t, repo, "blocker", "blocker/01")
	testutil.WriteFile(t, repo, "moved.txt", "m\n")
	testutil.CommitAll(t, repo, "main moves on")
	writeCompleteEpic(t, store, "blocker")
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	before, after, got := handMergeRange(t, store, repo, []string{"blocker"}, "merge", "-q", "--no-ff", "-m", "merge", "blocker")
	if e := got["blocker"]; e.RangeBase != before || e.RangeTip != after {
		t.Errorf("range = %q..%q, want %q..%q", e.RangeBase, e.RangeTip, before, after)
	}
}

func TestHandMerged_TwoEpicsInOneEntryGetNoRangeButBothMerged(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	trailerBranch(t, repo, "blocker", "blocker/01")
	runGitIn(t, repo, "checkout", "-q", "blocker")
	testutil.WriteFile(t, repo, "second.txt", "x\n")
	testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: other/01")
	runGitIn(t, repo, "branch", "other", "blocker")
	runGitIn(t, repo, "checkout", "-q", "main")
	writeCompleteEpic(t, store, "blocker")
	writeCompleteEpic(t, store, "other")
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker", "other")
	_, _, got := handMergeRange(t, store, repo, []string{"blocker", "other"}, "merge", "-q", "--ff-only", "blocker")
	for name, e := range got {
		if e.RangeBase != "" || e.RangeTip != "" {
			t.Errorf("%s range = %q..%q, want none", name, e.RangeBase, e.RangeTip)
		}
	}
}

func TestHandMerged_EpicWithNoTrailerCommitsGetsAnEmptyRangeAtMainsTip(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	runGitIn(t, repo, "checkout", "-q", "-b", "blocker", "main")
	testutil.WriteFile(t, repo, "plain.txt", "x\n")
	testutil.CommitAll(t, repo, "no trailer")
	runGitIn(t, repo, "checkout", "-q", "main")
	writeCompleteEpic(t, store, "blocker")
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	_, after, got := handMergeRange(t, store, repo, []string{"blocker"}, "merge", "-q", "--ff-only", "blocker")
	if e := got["blocker"]; e.RangeBase != after || e.RangeTip != after {
		t.Errorf("range = %q..%q, want empty at %q", e.RangeBase, e.RangeTip, after)
	}
}

func TestHandMerged_StampsSummedTotalsFromTheEpicsTickets(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	commitOnBranch(t, repo, "blocker")
	writeCompleteEpic(t, store, "blocker")
	path := filepath.Join(store, "proj", "blocker", "issues", "01-t.md")
	stamps := "\ntotal_tokens: 700\nactual_cost: 0.25\nfriction:\n  total_paused_secs: 9\n---\n\n"
	testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path), strings.Replace(servertest.ReadFile(t, path), "\n---\n\n", stamps, 1))
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	runGitIn(t, repo, "merge", "-q", "--ff-only", "blocker")

	waitUntil(t, "merged_at", func() bool {
		return !tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "blocker")).MergedAt.IsZero()
	})
	md := tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "blocker"))
	if md.TotalTokens == nil || *md.TotalTokens != 700 || md.ActualCost != 0.25 {
		t.Errorf("tokens/cost = %v/%v, want 700/0.25", md.TotalTokens, md.ActualCost)
	}
	if md.Friction == nil || md.Friction.TotalPausedSecs != 9 {
		t.Errorf("friction = %+v, want 9 paused secs", md.Friction)
	}
}

func TestHandMerged_FrictionIncludesACancelledTicket(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	commitOnBranch(t, repo, "blocker")
	writeCompleteEpic(t, store, "blocker")
	path := filepath.Join(store, "proj", "blocker", "issues", "01-t.md")
	stamps := "\ntotal_tokens: 700\nactual_cost: 0.25\nfriction:\n  total_paused_secs: 9\n---\n\n"
	testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path), strings.Replace(servertest.ReadFile(t, path), "\n---\n\n", stamps, 1))
	gone := "---\nid: \"02\"\nstatus: cancelled\ntype: implement\nfriction:\n  total_paused_secs: 4\n---\nBody.\n"
	testutil.WriteFile(t, filepath.Dir(path), "02-gone.md", gone)
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "blocker")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	runGitIn(t, repo, "merge", "-q", "--ff-only", "blocker")

	waitUntil(t, "merged_at", func() bool {
		return !tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "blocker")).MergedAt.IsZero()
	})
	md := tickets.LoadEpicTicketMD(filepath.Join(store, "proj", "blocker"))
	if md.Friction == nil || md.Friction.TotalPausedSecs != 13 {
		t.Errorf("friction = %+v, want 13 paused secs", md.Friction)
	}
	if md.TotalTokens == nil || *md.TotalTokens != 700 {
		t.Errorf("tokens = %v, want 700", md.TotalTokens)
	}
}

func TestHandMerged_EpicWithNoQueuedRootAndNoDependentIsNotChecked(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	writeCompleteEpic(t, store, "idle")
	writeCompleteEpic(t, store, "waited")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	var mu sync.Mutex
	var probed []string
	h.Server.Reconciler().SetMergedProbe(func(_, ancestor, _ string) (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		probed = append(probed, ancestor)
		return false, nil
	})
	// The dependent arrives after the swap, so "waited" is the control that proves polls run.
	servertest.WriteTicketWith(t, store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "dep", "waited")

	has := func(ref string) bool {
		mu.Lock()
		defer mu.Unlock()
		return slices.Contains(probed, ref)
	}
	waitUntil(t, "the waited-on epic to be checked", func() bool { return has("refs/heads/waited") })
	time.Sleep(200 * time.Millisecond) // negative wait: an out-of-scope probe would come within a few polls
	if has("refs/heads/idle") {
		t.Errorf("out-of-scope epic was checked: %v", probed)
	}
}
