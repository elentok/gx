package prflow_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func markMerged(t *testing.T, f *rigs.PRFlow) wire.QueueResult {
	t.Helper()
	res, err := f.H.Client.Tickets.EpicMarkMerged(t.Context(), "proj:epic-a")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// handMergedRig is a PR that was merged outside gx while GitHub still reports
// it OPEN, so the watcher's own merged path cannot race the verb under test.
func handMergedRig(t *testing.T) (*rigs.PRFlow, string) {
	t.Helper()
	f, sha := mergedRig(t)
	f.GH.Update(func(s *ghfake.State) { s.PRs[0].State = "OPEN" })
	return f, sha
}

func TestMarkMerged_StampsAMergeProjectEpicAndASecondCallIsANoOp(t *testing.T) {
	f := openRig(t, "")
	setProject(t, f, deliveryMerge)

	if res := markMerged(t, f); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	first := tickets.LoadEpicAt(f.EpicDir()).MergedAt
	if first.IsZero() {
		t.Fatal("merged_at not stamped")
	}
	if res := markMerged(t, f); res.Refused {
		t.Fatalf("second call refused: %+v", res)
	}
	if got := tickets.LoadEpicAt(f.EpicDir()).MergedAt; !got.Equal(first) {
		t.Errorf("second call moved merged_at from %v to %v", first, got)
	}
}

func TestMarkMerged_CountsLinesOfAnEpicOnItsListedBranch(t *testing.T) {
	f := openRig(t, "")
	setProject(t, f, deliveryMerge)
	repo := f.Origin.Local
	// The epic's only branch is the one its Design lists, not one named after its folder.
	servertest.RunGitIn(t, repo, "checkout", "-q", "epic-a")
	for i := range 2 {
		testutil.WriteFile(t, repo, fmt.Sprintf("t%d.txt", i), "x\ny\n")
		testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: epic-a/01")
	}
	servertest.RunGitIn(t, repo, "checkout", "-q", "main")
	servertest.RunGitIn(t, repo, "merge", "-q", "--ff-only", "epic-a")
	servertest.RunGitIn(t, repo, "branch", "-m", "epic-a", "listed-a")
	testutil.WriteFile(t, filepath.Join(f.Store, "proj", "map"), "ticket.md",
		"---\nkind: map\nslices:\n  - epic: epic-a\n    branch: listed-a\n---\n")
	f.Rescan(t)

	if res := markMerged(t, f); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	e := tickets.LoadEpicAt(f.EpicDir())
	if e.LinesAdded == nil || *e.LinesAdded != 4 {
		t.Errorf("lines added = %v, want 4", e.LinesAdded)
	}
}

// Large: a unit test cannot see the real reflog giving the same range for both squash and rebase delivery.
func TestMarkMerged_NoPRNumberStampsTheReflogRangeByTheSameRuleInBothDeliveryModes(t *testing.T) {
	cases := map[string]struct {
		trailers []string // trailer commits added to epic-a before the hand merge
		want     string   // "range", "none" or "empty"
	}{
		"matching entry":       {[]string{"epic-a/01"}, "range"},
		"entry shares commits": {[]string{"epic-a/01", "elsewhere/01"}, "none"},
		"no trailer commits":   {nil, "empty"},
	}
	for name, c := range cases {
		for mode, extra := range map[string]string{"merge": deliveryMerge, "pr": ""} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				f := openRig(t, "")
				setProject(t, f, extra)
				repo := f.Origin.Local
				servertest.RunGitIn(t, repo, "checkout", "-q", "epic-a")
				for i, tr := range c.trailers {
					testutil.WriteFile(t, repo, fmt.Sprintf("t%d.txt", i), "x\n")
					testutil.CommitAll(t, repo, "work\n\nRalph-Loop-Ticket: "+tr)
				}
				servertest.RunGitIn(t, repo, "checkout", "-q", "main")
				before := servertest.GitOut(t, repo, "rev-parse", "main")
				servertest.RunGitIn(t, repo, "merge", "-q", "--ff-only", "epic-a")
				after := servertest.GitOut(t, repo, "rev-parse", "main")

				if res := markMerged(t, f); res.Refused {
					t.Fatalf("refused: %+v", res)
				}
				e := tickets.LoadEpicAt(f.EpicDir())
				if e.MergedAt.IsZero() {
					t.Fatal("merged_at not stamped")
				}
				wantBase, wantTip := "", ""
				switch c.want {
				case "range":
					wantBase, wantTip = before, after
				case "empty":
					wantBase, wantTip = after, after
				}
				if e.RangeBase != wantBase || e.RangeTip != wantTip {
					t.Errorf("range = %q..%q, want %q..%q", e.RangeBase, e.RangeTip, wantBase, wantTip)
				}
			})
		}
	}
}

func TestMarkMerged_RefusesUnfinishedWork(t *testing.T) {
	cases := map[string]struct {
		ticket servertest.TicketOpts
		queue  bool
		want   string
	}{
		"incomplete": {servertest.TicketOpts{}, false, wire.ReasonNotComplete},
		"running":    {servertest.TicketOpts{Status: "claimed"}, false, wire.ReasonTicketLive},
		"queued":     {servertest.TicketOpts{}, true, wire.ReasonTicketLive},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := openRig(t, "")
			setProject(t, f, deliveryMerge)
			servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "more", c.ticket)
			f.Rescan(t)
			if c.queue {
				if res, err := f.H.Client.Queue.Add(t.Context(), "proj:epic-a/02", "claude"); err != nil || res.Refused {
					t.Fatalf("queue add: %+v %v", res, err)
				}
			}
			res := markMerged(t, f)
			if !res.Refused || res.Reason != c.want {
				t.Fatalf("result = %+v, want refusal %q", res, c.want)
			}
			if !tickets.LoadEpicAt(f.EpicDir()).MergedAt.IsZero() {
				t.Error("merged_at stamped on a refused epic")
			}
		})
	}
}

// Large: a unit test cannot see the real fast-forward happening before the stamp while watching and fixes are stopped.
func TestMarkMerged_OpenPRStopsWatchingCancelsFixesAndStampsAfterTheFastForward(t *testing.T) {
	f, sha := handMergedRig(t)
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "fix", servertest.TicketOpts{Type: "ci-fix"})
	f.Rescan(t)

	if res := markMerged(t, f); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	if e := tickets.LoadEpicAt(f.EpicDir()); e.MergedAt.IsZero() || e.MergeBlockKind != "" {
		t.Fatalf("merged_at %v, block %q", e.MergedAt, e.MergeBlockKind)
	}
	if got := strings.TrimSpace(servertest.GitOut(t, f.Origin.Local, "rev-parse", "main")); got != sha {
		t.Errorf("local main = %s, want %s", got, sha)
	}
	for _, tk := range tickets.LoadEpicAt(f.EpicDir()).Tickets {
		if tk.Type == string(schema.TypeCIFix) && tk.Status != string(schema.StatusCancelled) {
			t.Errorf("ci-fix %s is %s, want cancelled", tk.Identifier, tk.Status)
		}
	}
	want := []prflow.Kind{prflow.KindMarkedMerged, prflow.KindTrunkUpdated}
	if got := kinds(t, f); !slices.Equal(got, want) {
		t.Errorf("activity = %v, want %v (no \"PR merged\")", got, want)
	}
	f.Tick(t)
	if got := kinds(t, f); !slices.Equal(got, want) {
		t.Errorf("after a tick, activity = %v, want %v", got, want)
	}
}

// Large: a unit test cannot see a real local main ahead of origin making the stash merge refuse.
func TestStashMerge_RefusesWithLocalAheadWhenLocalMainHasCommitsOriginLacks(t *testing.T) {
	f, _ := handMergedRig(t)
	if err := os.WriteFile(filepath.Join(f.Origin.Local, "epic-a.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if res := markMerged(t, f); res.Reason != string(schema.PausePRDirtyTrunk) {
		t.Fatalf("mark-merged = %+v, want a pr-dirty-trunk pause", res)
	}
	if err := os.WriteFile(filepath.Join(f.Origin.Local, "ahead.txt"), []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.GitOut(t, f.Origin.Local, "add", "ahead.txt")
	servertest.GitOut(t, f.Origin.Local, "commit", "-q", "-m", "local only")

	res, err := f.H.Client.Tickets.EpicStashMerge(t.Context(), "proj:epic-a")

	if err != nil || res.Reason != wire.ReasonLocalAhead {
		t.Errorf("stash-merge = %+v, %v, want the local-ahead refusal", res, err)
	}
}

// Large: a unit test cannot see a real dirty trunk holding back merged_at until the files are clean.
func TestMarkMerged_DirtyTrunkKeepsMergedAtEmptyUntilTheTrunkIsClean(t *testing.T) {
	f, _ := handMergedRig(t)
	clash := filepath.Join(f.Origin.Local, "epic-a.txt")
	if err := os.WriteFile(clash, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := markMerged(t, f)
	if !res.Refused || res.Reason != string(schema.PausePRDirtyTrunk) {
		t.Fatalf("result = %+v, want a pr-dirty-trunk refusal", res)
	}
	if e := tickets.LoadEpicAt(f.EpicDir()); !e.MergedAt.IsZero() || e.MergeBlockKind != string(schema.PausePRDirtyTrunk) {
		t.Fatalf("merged_at %v, block %q", e.MergedAt, e.MergeBlockKind)
	}

	if err := os.Remove(clash); err != nil {
		t.Fatal(err)
	}
	f.Tick(t)
	if e := tickets.LoadEpicAt(f.EpicDir()); e.MergedAt.IsZero() || e.MergeBlockKind != "" {
		t.Errorf("after cleaning, merged_at %v, block %q", e.MergedAt, e.MergeBlockKind)
	}
}

// Large: a unit test cannot see real rebased commits being matched by headline when no merge commit exists.
func TestMarkMerged_RebaseOfAPREpicIsStampedByHeadlineWithNoMergeCommit(t *testing.T) {
	f, fork := twoCommitRig(t)
	last := f.Origin.SimulateRebaseMerge("epic-a", false)
	f.GH.Update(func(s *ghfake.State) { s.PRs[0].State = "OPEN" })
	if res := markMerged(t, f); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	wantRange(t, f, fork, last)
}

// handMergedChatRig is handMergedRig with chat notices counted.
func handMergedChatRig(t *testing.T) (*rigs.PRFlow, func(string) int) {
	t.Helper()
	f, count := chatRig(t, rigs.PRFlowOpts{})
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "01", "root", servertest.TicketOpts{Status: "done"})
	servertest.CommitOnBranch(t, f.Origin.Local, "epic-a")
	openPR(f)
	f.StampPR(t, 5, prURL)
	f.Origin.SimulateSquashMerge("epic-a")
	return f, count
}

// Large: a unit test cannot see the merged notice difference between a hand mark and a watcher-detected merge.
func TestMarkMerged_SendsNoMergedNoticeButAWatcherDetectedMergeDoes(t *testing.T) {
	hand, handCount := handMergedChatRig(t)
	hand.GH.Update(func(s *ghfake.State) { s.PRs[0].State = "OPEN" })
	if res := markMerged(t, hand); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	if tickets.LoadEpicAt(hand.EpicDir()).MergedAt.IsZero() {
		t.Fatal("merged_at not stamped")
	}

	// The watcher-detected merge is the control: once its notice has flushed,
	// the hand merge's would have too.
	watched, watchedCount := handMergedChatRig(t)
	watched.Tick(t)
	if got := rigs.WaitForChat(watchedCount, rigs.EpicMergedText); got != 1 {
		t.Fatalf("watcher-detected merge sent %d merged notices, want 1", got)
	}
	time.Sleep(2 * servertest.FlushInterval) // negative wait
	if got := handCount(rigs.EpicMergedText); got != 0 {
		t.Errorf("hand Mark as merged sent %d merged notices, want none", got)
	}
}
