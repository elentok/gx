package merge

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"os/exec"
	"strings"
	"testing"

	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets/schema"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/testutil"
)

// mergeFixture is a repo whose main branch can merge a commit from "iter".
func mergeFixture(t *testing.T, conflicting bool) (dir string, lp MergeParams) {
	t.Helper()
	dir = testutil.TempRepo(t)
	base, _ := git.RevParse(dir, "HEAD")
	testutil.MustGitExported(t, dir, "checkout", "-b", "iter", base)
	testutil.WriteFile(t, dir, "shared.txt", "iteration\n")
	testutil.CommitAll(t, dir, "iter shared")
	tip, _ := git.RevParse(dir, "HEAD")
	testutil.MustGitExported(t, dir, "checkout", "main")
	if conflicting {
		testutil.WriteFile(t, dir, "shared.txt", "main\n")
		testutil.CommitAll(t, dir, "main shared")
	}
	return dir, MergeParams{
		FeatureWorktree: dir,
		FeatureBranch:   "main",
		TicketID:        "03",
		SourceRange:     SourceRange{Base: base, Tip: tip},
	}
}

func headMessage(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "log", "-1", "--format=%B").Output()
	if err != nil {
		t.Fatalf("git log: %v", err)
	}
	return string(out)
}

func TestMergeTicket_Merged_StampsTrailerScopedByFeatureBranch(t *testing.T) {
	dir, lp := mergeFixture(t, false)

	res, err := MergeTicket(MergeDepsOf(fakes.TestDeps()), lp)
	if err != nil {
		t.Fatalf("MergeTicket: %v", err)
	}
	if res.Outcome != Merged {
		t.Fatalf("outcome = %q, want %q", res.Outcome, Merged)
	}
	if want := TicketTrailerValue("main", "03"); res.TrailerValue != want {
		t.Errorf("TrailerValue = %q, want %q", res.TrailerValue, want)
	}
	if head, _ := git.RevParse(dir, "HEAD"); res.SHA != head {
		t.Errorf("SHA = %q, want HEAD %q", res.SHA, head)
	}
	if !strings.Contains(headMessage(t, dir), TicketTrailerKey+": main/03") {
		t.Errorf("HEAD message lacks scoped trailer:\n%s", headMessage(t, dir))
	}
}

func TestMergeTicket_NoRecoverableSession_OmitsMetrics(t *testing.T) {
	dir, lp := mergeFixture(t, false)

	res, err := MergeTicket(MergeDepsOf(fakes.TestDeps()), lp)
	if err != nil {
		t.Fatalf("MergeTicket: %v", err)
	}
	if res.MetricsStamped {
		t.Error("MetricsStamped = true with no session, want false")
	}
	if msg := headMessage(t, dir); strings.Contains(msg, TokensTrailerKey) || strings.Contains(msg, ElapsedTrailerKey) {
		t.Errorf("metrics trailers fabricated without a session:\n%s", msg)
	}
}

func TestMergeTicket_UnreadableMergingSession_TrailersCarryContextOnly(t *testing.T) {
	dir, lp := mergeFixture(t, false)
	home := t.TempDir()
	fixture.WriteFakeTranscript(t, home, "/fake/worktrees/old", "sess-old", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		[3]any{"claude-sonnet-5", 7000, 0})
	lp.TicketPath = filepath.Join(t.TempDir(), "03-a.md")
	if err := os.WriteFile(lp.TicketPath, []byte("---\nid: \"03\"\nstatus: claimed\ntype: implement\nsession_ids: [sess-old]\n---\n# A\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	lp.Session = MergeSession{Agent: agent.AgentClaude, Cwd: "/fake/worktrees/new", ID: "sess-gone"}
	d := MergeDepsOf(fakes.TestDeps())
	d.SessionHomes = metrics.SessionHomes{Claude: home}

	res, err := MergeTicket(d, lp)
	if err != nil || res.Outcome != Merged || res.MetricsStamped {
		t.Fatalf("MergeTicket = (%+v, %v), want Merged without full metrics", res, err)
	}
	msg := headMessage(t, dir)
	if !strings.Contains(msg, TokensTrailerKey+": 7000") || strings.Contains(msg, ElapsedTrailerKey) || strings.Contains(msg, CostTrailerKey) {
		t.Errorf("want only the context trailer:\n%s", msg)
	}
}

func TestMergeTicket_MultiCommitPick_StampsEveryCommitMetricsOnHeadOnly(t *testing.T) {
	dir := testutil.TempRepo(t)
	base, _ := git.RevParse(dir, "HEAD")
	testutil.MustGitExported(t, dir, "checkout", "-b", "iter", base)
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		testutil.WriteFile(t, dir, f, f+"\n")
		testutil.CommitAll(t, dir, "add "+f)
	}
	tip, _ := git.RevParse(dir, "HEAD")
	testutil.MustGitExported(t, dir, "checkout", "main")
	testutil.WriteFile(t, dir, "before.txt", "x\n")
	testutil.CommitAll(t, dir, "before the pick")

	home := t.TempDir()
	ticketPath := filepath.Join(t.TempDir(), "03-a.md")
	if err := os.WriteFile(ticketPath, []byte("---\nid: \"03\"\nstatus: claimed\ntype: implement\n---\n# A\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	cwd := worktree.IterationWorktreePath("/fake/worktrees", "epic", "03")
	fixture.WriteFakeTranscript(t, home, cwd, "sess-multi", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		[3]any{"claude-sonnet-5", 1000, 0},
		[3]any{"claude-sonnet-5", 2000, 5000},
	)
	d := MergeDepsOf(fakes.TestDeps())
	d.SessionHomes = metrics.SessionHomes{Claude: home}
	lp := MergeParams{
		FeatureWorktree: dir, FeatureBranch: "main", TicketID: "03", TicketPath: ticketPath,
		SourceRange: SourceRange{Base: base, Tip: tip},
		Session:     MergeSession{Agent: agent.AgentClaude, Cwd: cwd, ID: "sess-multi"},
	}

	res, err := MergeTicket(d, lp)
	if err != nil || res.Outcome != Merged || !res.MetricsStamped {
		t.Fatalf("MergeTicket = (%+v, %v), want Merged with metrics", res, err)
	}

	if head, _ := git.RevParse(dir, "HEAD"); res.SHA != head {
		t.Errorf("SHA = %q, want rewritten HEAD %q", res.SHA, head)
	}
	out, err := exec.Command("git", "-C", dir, "log", "--format=%s%x00%B%x01", "-5").Output()
	if err != nil {
		t.Fatalf("git log: %v", err)
	}
	var msgs []string
	for c := range strings.SplitSeq(strings.TrimSpace(string(out)), "\x01") {
		msgs = append(msgs, strings.TrimSpace(c))
	}
	// Newest first: c, b, a (the pick), then the commit before it.
	for i, m := range msgs[:3] {
		if n := strings.Count(m, TicketTrailerKey+":"); n != 1 {
			t.Errorf("pick commit %d has %d ticket trailers, want 1:\n%s", i, n, m)
		}
		hasMetrics := strings.Contains(m, TokensTrailerKey) || strings.Contains(m, ElapsedTrailerKey)
		if hasMetrics != (i == 0) {
			t.Errorf("pick commit %d metrics trailers = %v, want HEAD only:\n%s", i, hasMetrics, m)
		}
	}
	if strings.Contains(msgs[3], TicketTrailerKey) {
		t.Errorf("commit before the pick was stamped:\n%s", msgs[3])
	}
}

func TestMergeTicket_SecondCall_IsAlreadyAppliedWithoutRestamp(t *testing.T) {
	dir, lp := mergeFixture(t, false)
	d := MergeDepsOf(fakes.TestDeps())

	first, err := MergeTicket(d, lp)
	if err != nil || first.Outcome != Merged {
		t.Fatalf("first MergeTicket = (%+v, %v), want Merged", first, err)
	}
	msg := headMessage(t, dir)

	second, err := MergeTicket(d, lp)
	if err != nil {
		t.Fatalf("second MergeTicket: %v", err)
	}
	if second.Outcome != AlreadyApplied {
		t.Fatalf("second outcome = %q, want %q", second.Outcome, AlreadyApplied)
	}
	if second.SHA != first.SHA {
		t.Errorf("second SHA = %q, want %q", second.SHA, first.SHA)
	}
	if got := headMessage(t, dir); got != msg {
		t.Errorf("HEAD message changed on second call:\n%s\nwas:\n%s", got, msg)
	}
}

func TestMergeTicket_TrailerOnly_IsAmbiguousNamingTheSHAs(t *testing.T) {
	_, lp := mergeFixture(t, false)
	lp.RecordedSHA = "recorded"
	d := MergeDepsOf(fakes.TestDeps())
	d.IsAncestor = func(dir, ancestor, descendant string) (bool, error) { return false, nil }
	d.PatchesApplied = func(dir, upstream, base, branch string) (bool, error) { return false, nil }
	lp.TicketPath = filepath.Join(t.TempDir(), "proj", "folder", "issues", "03-x.md")
	var got []string
	d.MergedTickets = func(dir, base, branch string, names []string) (map[string]bool, error) {
		got = names
		return map[string]bool{"03": true}, nil
	}

	res, err := MergeTicket(d, lp)
	if !slices.Equal(got, []string{"folder"}) {
		t.Errorf("names = %v, want the epic folder", got)
	}
	var amb *AmbiguousMergeError
	if !errors.As(err, &amb) {
		t.Fatalf("MergeTicket = (%+v, %v), want an ambiguous-merge error", res, err)
	}
	for _, want := range []string{"03", "main", "recorded", lp.SourceRange.Base, lp.SourceRange.Tip} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("reason %q does not name %q", err.Error(), want)
		}
	}
}

// The epic folder is the feature branch, while the ticket line on it names the
// epic's stored or listed branch.
func TestMergeTicket_TrailerUnderAnotherEpicName_IsAmbiguous(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"stored branch": {"main/ticket.md": "---\nbranch_name: other\n---\n# E\n"},
		"listed branch": {
			"main/ticket.md":   "---\nstatus: open\n---\n# E\n",
			"design/ticket.md": "---\nkind: map\nslices:\n  - {epic: main, branch: other}\n---\n# D\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, lp := mergeFixture(t, false)
			testutil.WriteFile(t, dir, "earlier.txt", "x\n")
			testutil.CommitAll(t, dir, "earlier merge\n\n"+TicketTrailerKey+": proj:other/03")
			store := t.TempDir()
			for path, body := range files {
				testutil.WriteFile(t, store, "proj/"+path, body)
			}
			lp.TicketPath = filepath.Join(store, "proj", "main", "issues", "03-x.md")

			res, err := MergeTicket(MergeDepsOf(fakes.TestDeps()), lp)

			var amb *AmbiguousMergeError
			if !errors.As(err, &amb) {
				t.Fatalf("MergeTicket = (%+v, %v), want an ambiguous-merge error", res, err)
			}
		})
	}
}

func TestMergeTicket_TrailerOnlyWithoutRecordedSHA_SaysNone(t *testing.T) {
	_, lp := mergeFixture(t, false)
	d := MergeDepsOf(fakes.TestDeps())
	d.PatchesApplied = func(dir, upstream, base, branch string) (bool, error) { return false, nil }
	d.MergedTickets = func(dir, base, branch string, _ []string) (map[string]bool, error) {
		return map[string]bool{"03": true}, nil
	}

	_, err := MergeTicket(d, lp)
	if err == nil || !strings.Contains(err.Error(), "recorded SHA none") {
		t.Fatalf("MergeTicket err = %v, want it to say recorded SHA none", err)
	}
}

func TestMergeTicket_RecordedSHARung_DetectsAlreadyApplied(t *testing.T) {
	_, lp := mergeFixture(t, false)
	lp.RecordedSHA = "recorded"
	d := MergeDepsOf(fakes.TestDeps())
	d.IsAncestor = func(dir, ancestor, descendant string) (bool, error) { return ancestor == "recorded", nil }

	res, err := MergeTicket(d, lp)
	if err != nil || res.Outcome != AlreadyApplied || res.SHA != "recorded" {
		t.Fatalf("MergeTicket = (%+v, %v), want AlreadyApplied at recorded SHA", res, err)
	}
}

// A range whose commits are already on the feature branch (e.g. `merge --from
// X^ --to X` for a merged X) has no git cherry output at all, which
// PatchesApplied reads as "unverified"; re-picking it would conflict with
// itself or come up empty.
func TestMergeTicket_RangeAlreadyOnFeatureBranch_IsAlreadyApplied(t *testing.T) {
	dir, lp := mergeFixture(t, false)
	testutil.MustGitExported(t, dir, "merge", "--ff-only", lp.SourceRange.Tip)
	commitOnMain(t, dir, "later.txt")
	tip := lp.SourceRange.Tip
	lp.SourceRange.Tip = "iter" // a branch name resolves to its commit

	assertAlreadyAppliedAt(t, lp, tip)
}

// commitOnMain puts an unrelated commit on the checked-out branch and returns it.
func commitOnMain(t *testing.T, dir, file string) string {
	t.Helper()
	testutil.WriteFile(t, dir, file, file+"\n")
	testutil.CommitAll(t, dir, "add "+file)
	sha, err := git.RevParse(dir, "HEAD")
	if err != nil {
		t.Fatalf("RevParse: %v", err)
	}
	return sha
}

func assertAlreadyAppliedAt(t *testing.T, lp MergeParams, sha string) {
	t.Helper()
	res, err := MergeTicket(MergeDepsOf(fakes.TestDeps()), lp)
	if err != nil || res.Outcome != AlreadyApplied {
		t.Fatalf("MergeTicket = (%+v, %v), want AlreadyApplied", res, err)
	}
	if res.SHA != sha {
		t.Errorf("SHA = %q, want %q", res.SHA, sha)
	}
}

func TestMergeTicket_TipCherryPicked_NamesThePickedCommit(t *testing.T) {
	dir, lp := mergeFixture(t, false)
	commitOnMain(t, dir, "before.txt")
	testutil.MustGitExported(t, dir, "cherry-pick", lp.SourceRange.Tip)
	picked, _ := git.RevParse(dir, "HEAD")
	commitOnMain(t, dir, "later.txt")

	assertAlreadyAppliedAt(t, lp, picked)
}

// twoCommitRange adds a second commit to the fixture's iteration branch.
func twoCommitRange(t *testing.T) (dir string, lp MergeParams) {
	t.Helper()
	dir, lp = mergeFixture(t, false)
	testutil.MustGitExported(t, dir, "checkout", "iter")
	lp.SourceRange.Tip = commitOnMain(t, dir, "second.txt")
	testutil.MustGitExported(t, dir, "checkout", "main")
	return dir, lp
}

func TestMergeTicket_TwoCommitRangePicked_NamesTheMatchOfTip(t *testing.T) {
	dir, lp := twoCommitRange(t)
	commitOnMain(t, dir, "before.txt")
	testutil.MustGitExported(t, dir, "cherry-pick", lp.SourceRange.Base+".."+lp.SourceRange.Tip)
	picked, _ := git.RevParse(dir, "HEAD")
	commitOnMain(t, dir, "later.txt")

	assertAlreadyAppliedAt(t, lp, picked)
}

// No single commit on the branch holds Tip's change, so none is named.
func TestMergeTicket_SquashedRange_HasNoSHA(t *testing.T) {
	dir, lp := twoCommitRange(t)
	testutil.MustGitExported(t, dir, "merge", "--squash", "iter")
	testutil.CommitAll(t, dir, "squash")
	d := MergeDepsOf(fakes.TestDeps())
	// git cherry cannot see a squash, so the ladder is told the range is applied.
	d.PatchesApplied = func(dir, upstream, base, branch string) (bool, error) { return true, nil }

	res, err := MergeTicket(d, lp)
	if err != nil || res.Outcome != AlreadyApplied {
		t.Fatalf("MergeTicket = (%+v, %v), want AlreadyApplied", res, err)
	}
	if res.SHA != "" {
		t.Errorf("SHA = %q, want empty", res.SHA)
	}
}

func TestMergeTicket_Conflict_IsAResultNotAnError(t *testing.T) {
	dir, lp := mergeFixture(t, true)

	res, err := MergeTicket(MergeDepsOf(fakes.TestDeps()), lp)
	if err != nil {
		t.Fatalf("MergeTicket error = %v, want nil on conflict", err)
	}
	if res.Outcome != Conflicted {
		t.Fatalf("outcome = %q, want %q", res.Outcome, Conflicted)
	}
	if inProgress, _ := history.CherryPickInProgress(dir); !inProgress {
		t.Error("sequencer not left in progress after conflict")
	}
}

// appliedSessionFixture merges the fixture's commit, then points lp at a ticket
// file with the given frontmatter cost and a recoverable Claude session.
func appliedSessionFixture(t *testing.T, cost string) (lp MergeParams, d MergeDeps, ticketPath string) {
	t.Helper()
	home := t.TempDir()
	_, lp = mergeFixture(t, false)
	d = MergeDepsOf(fakes.TestDeps())
	d.SessionHomes = metrics.SessionHomes{Claude: home}
	if res, err := MergeTicket(d, lp); err != nil || res.Outcome != Merged {
		t.Fatalf("first MergeTicket = (%+v, %v), want Merged", res, err)
	}

	ticketPath = filepath.Join(t.TempDir(), "03-a.md")
	body := "---\nid: \"03\"\nstatus: claimed\ntype: implement\n" + cost + "---\n# A\n"
	if err := os.WriteFile(ticketPath, []byte(body), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	cwd := worktree.IterationWorktreePath("/fake/worktrees", "epic", "03")
	fixture.WriteFakeTranscript(t, home, cwd, "sess-applied", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		[3]any{"claude-sonnet-5", 1000, 0},
		[3]any{"claude-sonnet-5", 2000, 5000},
	)
	lp.TicketPath = ticketPath
	lp.Session = MergeSession{Agent: agent.AgentClaude, Cwd: cwd, ID: "sess-applied"}
	return lp, d, ticketPath
}

func TestMergeTicket_AlreadyApplied_ZeroCostWithSession_StampsMetrics(t *testing.T) {
	lp, d, ticketPath := appliedSessionFixture(t, "")
	msg := headMessage(t, lp.FeatureWorktree)

	res, err := MergeTicket(d, lp)
	if err != nil || res.Outcome != AlreadyApplied {
		t.Fatalf("MergeTicket = (%+v, %v), want AlreadyApplied", res, err)
	}
	if !res.MetricsStamped {
		t.Error("MetricsStamped = false, want true")
	}
	raw, _ := os.ReadFile(ticketPath)
	ticket, err := schema.ParseTicketFromRaw(string(raw), ticketPath)
	if err != nil || ticket.ActualCost == 0 {
		t.Errorf("ActualCost = %v (err %v), want non-zero:\n%s", ticket.ActualCost, err, raw)
	}
	if got := headMessage(t, lp.FeatureWorktree); got != msg {
		t.Errorf("HEAD message changed (trailer re-stamped):\n%s\nwas:\n%s", got, msg)
	}
}

func TestMergeTicket_AlreadyApplied_AlreadyStamped_StampsNothing(t *testing.T) {
	lp, d, ticketPath := appliedSessionFixture(t, "total_tokens: 100\nactual_cost: 1.5\n")

	res, err := MergeTicket(d, lp)
	if err != nil || res.Outcome != AlreadyApplied {
		t.Fatalf("MergeTicket = (%+v, %v), want AlreadyApplied", res, err)
	}
	if res.MetricsStamped {
		t.Error("MetricsStamped = true with total_tokens already stamped, want false")
	}
	raw, _ := os.ReadFile(ticketPath)
	if !strings.Contains(string(raw), "actual_cost: 1.5") {
		t.Errorf("cost overwritten:\n%s", raw)
	}
}

func TestMergeTicket_AlreadyApplied_NoSession_StampsNothing(t *testing.T) {
	lp, d, ticketPath := appliedSessionFixture(t, "")
	lp.Session = MergeSession{}

	res, err := MergeTicket(d, lp)
	if err != nil || res.Outcome != AlreadyApplied {
		t.Fatalf("MergeTicket = (%+v, %v), want AlreadyApplied", res, err)
	}
	if res.MetricsStamped {
		t.Error("MetricsStamped = true with no session, want false")
	}
	raw, _ := os.ReadFile(ticketPath)
	if strings.Contains(string(raw), "actual_cost") {
		t.Errorf("metrics written without a session:\n%s", raw)
	}
}
