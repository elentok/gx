package prflows

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/catalog/stages"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// prFlowRow is the pr-flow epic's row of /v1/epics.
func (r *running) prFlowRow(t *testing.T) wire.EpicListRow {
	t.Helper()
	list := r.epicList(t)
	for _, row := range list.Epics {
		if row.Name == spec.PRFlowEpic {
			return row
		}
	}
	t.Fatalf("no epic %s in %+v", spec.PRFlowEpic, list.Epics)
	return wire.EpicListRow{}
}

// epicList is /v1/epics with every finished row.
func (r *running) epicList(t *testing.T) (list wire.EpicList) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "epics", "--all-finished", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

func (r *running) detail(t *testing.T, address string) (d wire.EpicDetail) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "epics", "detail", address, "--json")), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// Large: a scripted PR could give wrong card words or checks, or a merge stamp; only a live server polling the fake gh shows it.
func TestPRFlowScenarios_CardsShowTheScriptedPR(t *testing.T) {
	t.Parallel()
	cases := []struct {
		scenario   string
		done       int
		words      string
		checks     string
		chipHas    string
		wantFixing bool
	}{
		{"pr-flow-draft-ci-running", 8, "PR draft · CI running", "2 of 5 checks running", "draft", false},
		{"pr-flow-fixing", 9, "Fixing CI (attempt 1 of 3)", "go-test failed", "#412", true},
		{"pr-flow-ready", 9, "Ready for review", "5 of 5 checks passed", "ready", false},
	}
	for _, tc := range cases {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			r := start(t, tc.scenario)
			if _, err := os.Stat(r.GHState); err != nil || r.Origin == "" {
				t.Fatalf("gh_state = %q, origin = %q, want a state file and an origin", r.GHState, r.Origin)
			}
			// The first watcher poll fills the live PR info.
			var row wire.EpicListRow
			if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
				row = r.prFlowRow(t)
				return row.PR != nil && row.PR.Checks == tc.checks && row.StatusWords == tc.words
			}) {
				t.Fatalf("row = %+v (pr %+v), want status words %q and checks %q", row, row.PR, tc.words, tc.checks)
			}
			if row.Done != tc.done || row.Total != tc.done+boolInt(tc.wantFixing) {
				t.Errorf("done/total = %d/%d, want %d done of %d", row.Done, row.Total, tc.done, tc.done+boolInt(tc.wantFixing))
			}
			if row.PR.Number != spec.PRFlowNumber || row.PR.URL != spec.PRFlowURL || !strings.Contains(row.PR.Chip, tc.chipHas) {
				t.Errorf("pr = %+v, want #%d at %s with chip containing %q", row.PR, spec.PRFlowNumber, spec.PRFlowURL, tc.chipHas)
			}
			r.assertNotStamped(t)
			r.Stop(t)
		})
	}
}

// assertNotStamped reads the row after the stamp delay: a PR epic that is
// still open must stay unmerged, which only a late read can catch.
func (r *running) assertNotStamped(t *testing.T) {
	t.Helper()
	time.Sleep(4 * time.Second)
	if row := r.prFlowRow(t); !row.MergedAt.IsZero() {
		t.Errorf("open PR epic stamped merged_at: %+v", row)
	}
}

func kinds(as []wire.CardAction) (out []wire.CardActionKind) {
	for _, a := range as {
		out = append(out, a.Kind)
	}
	return out
}

func TestPRFlowScenarios_BlockedAndAwaitingCards(t *testing.T) {
	t.Parallel()
	cases := []struct {
		scenario, words, pill string
		actions               []wire.CardActionKind
		after                 func(t *testing.T, r *running, row wire.EpicListRow)
	}{
		{"pr-flow-ci-failing", "CI failing", "CI failing", []wire.CardActionKind{wire.CardActionTryAgain}, checkActivityList},
		{"pr-flow-merge-blocked", "PR merged", "Merge blocked", []wire.CardActionKind{wire.CardActionStashMerge, wire.CardActionMerge}, checkMergeAfterCleaning},
		{"pr-flow-awaiting", "Implemented", "Awaiting PR", []wire.CardActionKind{wire.CardActionCreatePR}, nil},
		{"pr-flow-merge-project", "Implemented", "Awaiting merge", []wire.CardActionKind{wire.CardActionMerge}, checkCreatePRRefused},
	}
	for _, tc := range cases {
		t.Run(tc.scenario, func(t *testing.T) {
			t.Parallel()
			r := start(t, tc.scenario)
			var row wire.EpicListRow
			if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
				row = r.prFlowRow(t)
				return row.StatusWords == tc.words && row.StatePill == tc.pill
			}) {
				t.Fatalf("row = %+v, want status words %q and pill %q", row, tc.words, tc.pill)
			}
			// The card may carry more buttons (open epic, open PR); these come in this order.
			got := kinds(row.Actions)
			if pos := slices.Index(got, tc.actions[0]); pos < 0 || !slices.Equal(got[pos:min(pos+len(tc.actions), len(got))], tc.actions) {
				t.Errorf("actions = %v, want %v in a row", got, tc.actions)
			}
			if tc.scenario == "pr-flow-merge-project" && slices.Contains(got, wire.CardActionCreatePR) {
				t.Errorf("actions = %v, want no Create PR in a merge project", got)
			}
			if tc.after != nil {
				tc.after(t, r, row)
			}
			r.Stop(t)
		})
	}
}

func checkCreatePRRefused(t *testing.T, r *running, row wire.EpicListRow) {
	t.Helper()
	res, err := r.api().Tickets.EpicCreatePR(context.Background(), row.Address)
	if err != nil || !res.Refused || !strings.Contains(res.Message, "merges locally") {
		t.Errorf("create-pr = %+v, %v; want the merge-delivery refusal", res, err)
	}
}

// checkActivityList:seven entries, newest first, the fix entries linking tickets 11 and 10.
func checkActivityList(t *testing.T, r *running, row wire.EpicListRow) {
	t.Helper()
	d := r.detail(t, row.Address)
	if len(d.PRActivity) != 7 {
		t.Fatalf("activity = %+v, want 7 entries", d.PRActivity)
	}
	if d.PRActivity[0].Text != "Paused: go-test failed 3 times" || d.PRActivity[6].Text != "Draft PR opened" {
		t.Errorf("activity = %+v, want newest first from the pause to the draft PR", d.PRActivity)
	}
	var fixes []string
	for _, e := range d.PRActivity {
		if e.Text == "Fix pushed" {
			fixes = append(fixes, e.Ticket)
		}
	}
	if len(fixes) != 2 || !strings.HasSuffix(fixes[0], "/11") || !strings.HasSuffix(fixes[1], "/10") {
		t.Errorf("fix entries link %v, want tickets 11 then 10", fixes)
	}
}

// checkMergeAfterCleaning: cleaning Trunk and pressing Merge stamps merged_at.
func checkMergeAfterCleaning(t *testing.T, r *running, row wire.EpicListRow) {
	t.Helper()
	if !row.MergedAt.IsZero() {
		t.Fatalf("merged_at = %v before the merge", row.MergedAt)
	}
	if err := os.Remove(filepath.Join(r.Repo(), "same.txt")); err != nil {
		t.Fatal(err)
	}
	// The watcher also retries the Trunk update on its own tick, so the press
	// may find the epic already merged; either way merged_at ends up stamped.
	cmd := exec.Command(fixturetest.GxBin, "server", "epics", "merge", row.Address)
	cmd.Env = r.Env
	if out, err := cmd.CombinedOutput(); err != nil && !strings.Contains(string(out), "already-merged") {
		t.Fatalf("merge: %v\n%s", err, out)
	}
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool { return !r.prFlowRow(t).MergedAt.IsZero() }) {
		t.Fatalf("merged_at still empty: %+v", r.prFlowRow(t))
	}
}

// startImplemented adds the feature worktree an implemented epic leaves behind,
// which the PR text agent runs in.
func startImplemented(t *testing.T, scenario string) *running {
	t.Helper()
	r := start(t, scenario)
	dir := filepath.Join(r.Repo(), ".worktrees", spec.PRFlowEpic)
	info, err := git.IdentifyDir(r.Repo())
	if err == nil {
		err = git.AddWorktreeOnBranch(info.Repo, spec.PRFlowEpic, dir)
	}
	if err != nil {
		t.Fatalf("worktree add: %v", err)
	}
	return r
}

// The flows below drive Create PR. A finished text does not wake the watcher,
// whose idle wait outlasts a test, so restarting the server is the "next poll".
func (r *running) nextPoll(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	old, err := r.api().Handshake(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// A restart is refused while an agent is starting or a merge runs, so wait
	// for that work to end.
	var res ops.RestartResult
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		check, err := r.api().Admin.RestartCheck(ctx)
		if err != nil {
			t.Fatal(err)
		}
		res, err = r.api().Admin.Restart(ctx, ops.NewRestartRequest(check))
		if err != nil {
			t.Fatal(err)
		}
		return res.Reason != ops.ReasonRestartBlocked
	}) || res.Refused {
		t.Fatalf("restart = %+v", res)
	}
	r.waitFor(t, "the restarted server", func() bool {
		h, err := r.api().Handshake(ctx)
		return err == nil && h.Pid != old.Pid
	})
}

// write fails the test unless a queue write was accepted.
func write(t *testing.T, res wire.QueueResult, err error) {
	t.Helper()
	if err != nil || res.Refused {
		t.Fatalf("write = %+v, %v", res, err)
	}
}

func (r *running) setAutoPR(t *testing.T, on bool) {
	t.Helper()
	res, err := r.api().Admin.SetSettings(context.Background(), ops.SettingsWriteRequest{
		Project: "demo",
		Changes: []ops.SettingChange{{Key: "auto-pr", Value: json.RawMessage(strconv.FormatBool(on))}},
	})
	if err != nil || res.Refused {
		t.Fatalf("set auto-pr = %+v, %v", res, err)
	}
}

// unhold removes a hold file.
func (r *running) unhold(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

func (r *running) waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, ok) {
		t.Fatalf("%s not reached: %+v", what, r.stageDetail(t, stageEpic))
	}
}

func (r *running) waitState(t *testing.T, want wire.EpicState) {
	t.Helper()
	r.waitFor(t, string(want), func() bool { return r.stageDetail(t, stageEpic).State == want })
}

func (r *running) waitRow(t *testing.T, state wire.EpicListState, words string) {
	t.Helper()
	var row wire.EpicListRow
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		row = r.prFlowRow(t)
		return row.State == state && strings.HasPrefix(row.StatusWords, words)
	}) {
		t.Fatalf("row = %+v, want state %q and words %q", row, state, words)
	}
}

// waitDraft waits for the one open draft on the fake gh and its pr_number on the epic.
func (r *running) waitDraft(t *testing.T) {
	t.Helper()
	r.waitFor(t, "an open draft with pr_number", func() bool {
		pr := r.stageDetail(t, stageEpic).PR
		return pr != nil && slices.ContainsFunc(r.ghPRs(t), func(p ghfake.PR) bool {
			return p.Number == pr.Number && p.Head == spec.PRFlowEpic && p.State == "OPEN" && p.Draft
		})
	})
}

func (r *running) assertNoOpenPR(t *testing.T) {
	t.Helper()
	if prs := r.ghPRs(t); slices.ContainsFunc(prs, func(p ghfake.PR) bool { return p.State == "OPEN" }) {
		t.Errorf("PRs = %+v, want none open", prs)
	}
}

// pauseBehindOther queues another epic on a paused queue, so that "first in the
// queue" has something to be ahead of.
func (r *running) pauseBehindOther(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	res, err := r.api().Queue.Pause(ctx)
	write(t, res, err)
	dir := filepath.Join(r.Root(), "data", "gx", "tickets", "demo", "other-work")
	testutil.WriteFile(t, dir, "ticket.md", "---\nstatus: open\n---\n\n# Other work\n")
	testutil.WriteFile(t, filepath.Join(dir, "issues"), "01-step.md", "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n\n# Step\n")
	r.waitFor(t, "other-work queued", func() bool {
		res, err := r.api().Queue.Add(ctx, "demo:other-work", "")
		return err == nil && !res.Refused
	})
}

func (r *running) assertQueuedFirst(t *testing.T) {
	t.Helper()
	items, err := r.api().Queue.Items(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	at := func(name string) int {
		return slices.IndexFunc(items, func(i wire.QueueItem) bool { return strings.Contains(i.Address, name) })
	}
	if epic, other := at(spec.PRFlowEpic), at("other-work"); epic < 0 || other < 0 || epic > other {
		t.Errorf("queue = %+v, want %s ahead of other-work", items, spec.PRFlowEpic)
	}
}

// removeBeforeCreatePR takes the epic off the paused queue without Create PR:
// after a first press the page offers no second one.
func (r *running) removeBeforeCreatePR(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	res, err := r.api().Queue.Add(ctx, stageEpic+"/01", "")
	write(t, res, err)
	res, err = r.api().Queue.Remove(ctx, stageEpic+"/01")
	write(t, res, err)
	r.waitFor(t, "the epic removed", func() bool { return r.stageDetail(t, stageEpic).Removed })

	d := r.stageDetail(t, stageEpic)
	hasText := slices.ContainsFunc(d.Rows, func(row wire.EpicDetailRow) bool { return row.Type == "pr-text" })
	if d.State != wire.EpicStateAwaitingPR || hasText {
		t.Fatalf("detail = %+v, want Awaiting PR with no pr-text ticket", d)
	}
}

func TestPRFlow_CreatePRGoesThroughTheStagesToADraft(t *testing.T) {
	t.Parallel()
	for name, removed := range map[string]bool{"never queued": false, "removed from the queue": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startImplemented(t, "pr-flow-awaiting")
			r.pauseBehindOther(t)
			if removed {
				r.removeBeforeCreatePR(t)
			}
			r.createPR(t)
			r.assertQueuedFirst(t)
			r.wantTicket(t, "10", "open")
			r.waitRow(t, wire.EpicListWritingPRText, "Waiting")
			res, err := r.api().Queue.Resume(context.Background())
			write(t, res, err)
			r.waitRow(t, wire.EpicListWritingPRText, "Writing")
			r.unhold(t, r.HoldFile)
			r.waitRow(t, wire.EpicListOpeningPR, "Opening PR")
			r.assertNoOpenPR(t)
			r.nextPoll(t)
			r.waitDraft(t)
			r.Stop(t)
		})
	}
}

// Auto-PR is on while the text is written and off again before the draft opens.
func TestPRFlow_ATextWrittenUnderAutoPROpensItsDraftWithAutoPROff(t *testing.T) {
	t.Parallel()
	r := startImplemented(t, "pr-flow-awaiting")
	r.setAutoPR(t, true)
	r.createPR(t)
	r.unhold(t, r.HoldFile)
	r.waitState(t, wire.EpicStateOpeningPR)
	r.setAutoPR(t, false)
	r.assertNoOpenPR(t)
	r.nextPoll(t)
	r.waitDraft(t)
	r.Stop(t)
}

func TestPRFlow_ARefusedPushStaysInOpeningPR(t *testing.T) {
	t.Parallel()
	r := startImplemented(t, "pr-flow-awaiting-refused")
	r.createPR(t)
	r.unhold(t, r.HoldFile)
	r.waitState(t, wire.EpicStateOpeningPR)
	r.nextPoll(t)
	r.waitFor(t, "a refused push", func() bool {
		log, err := ghfake.ReadPushLog(r.Origin)
		return err == nil && len(log) > 0 && log[0].Refused
	})
	r.waitRow(t, wire.EpicListOpeningPR, "Could not open PR")
	r.assertNoOpenPR(t)
	r.Stop(t)
}

func TestPRFlow_CancellingTheTextTicketOpensNoPR(t *testing.T) {
	t.Parallel()
	r := startImplemented(t, "pr-flow-awaiting")
	// Paused, so the cancel cannot race the agent's launch.
	res, err := r.api().Queue.Pause(context.Background())
	write(t, res, err)
	r.createPR(t)
	r.waitRow(t, wire.EpicListWritingPRText, "Waiting")
	res, err = r.api().Tickets.Cancel(context.Background(), stageEpic+"/10", false)
	write(t, res, err)
	res, err = r.api().Queue.Resume(context.Background())
	write(t, res, err)
	r.waitState(t, wire.EpicStateAwaitingPR)
	r.nextPoll(t)
	// Nothing marks the end of a poll that opens nothing.
	time.Sleep(3 * time.Second)
	r.assertNoOpenPR(t)
	r.waitState(t, wire.EpicStateAwaitingPR)
	r.Stop(t)
}

// The push of both opening scenarios is held until PushHoldFile is removed.
func TestPRFlow_TheNextPollOpensAFinishedText(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"pr-flow-opening", "pr-flow-opening-removed"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			r := start(t, scenario)
			r.waitState(t, wire.EpicStateOpeningPR)
			r.assertNoOpenPR(t)
			r.unhold(t, filepath.Join(r.Origin, stages.PushHoldFile))
			r.nextPoll(t)
			r.waitDraft(t)
			r.Stop(t)
		})
	}
}

func TestPRFlow_AClosedPRReturnsTheEpicToAwaitingPR(t *testing.T) {
	t.Parallel()
	r := start(t, "pr-flow-opening")
	r.unhold(t, filepath.Join(r.Origin, stages.PushHoldFile))
	r.nextPoll(t)
	r.waitDraft(t)
	r.ghState(t, func(s *ghfake.State) { s.PRs[0].State = "CLOSED" })
	r.nextPoll(t)
	r.waitState(t, wire.EpicStateAwaitingPR)
	r.assertNoOpenPR(t)
	r.Stop(t)
}

func TestPRFlow_TryAgainQueuesANewTextTicketFirst(t *testing.T) {
	t.Parallel()
	r := start(t, "pr-flow-text-failed")
	r.pauseBehindOther(t)
	r.waitRow(t, wire.EpicListPRTextFailed, "")
	res, err := r.api().Tickets.EpicTryAgain(context.Background(), stageEpic)
	write(t, res, err)
	r.assertQueuedFirst(t)
	r.wantTicket(t, "13", "open")
	r.Stop(t)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
