package webflows

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake/judgeplay"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

const judgeWait = 20 * time.Second

// fileFollowUp files a bug whose Problem opens with tag and holds directive,
// and returns its address. The tag is how a result is found later: a closed or
// moved follow-up gets a new address, but keeps its title.
func (r *running) fileFollowUp(t *testing.T, project, tag, directive string) string {
	t.Helper()
	return strings.TrimSpace(r.Gx(t, "tickets", "follow-up", "add", project+":follow-ups", "--body", followUpBody(tag, directive)))
}

func followUpBody(tag, directive string) string {
	return "---\ncategory: bug\n---\n\n## Source\n\nthe fixture\n\n## Problem\n\n" + tag + " export misbehaves.\n\njudge: " + directive + "\n\n## Suggested fix\n\nGuard it.\n\n## Evidence\n\nSeen in the fixture.\n"
}

// resultOf is the result row of the follow-up filed with tag, once it has one.
func (r *running) resultOf(t *testing.T, tag string) (followuplist.FollowUpResult, bool) {
	t.Helper()
	for _, res := range r.followUps(t).Results {
		if strings.HasPrefix(strings.ToLower(res.Title), tag+" ") {
			return res, true
		}
	}
	return followuplist.FollowUpResult{}, false
}

func (r *running) waitResult(t *testing.T, tag string) followuplist.FollowUpResult {
	t.Helper()
	var got followuplist.FollowUpResult
	testutil.WaitFor(t, judgeWait, "a result for "+tag, func() bool {
		var ok bool
		got, ok = r.resultOf(t, tag)
		return ok
	})
	return got
}

func (r *running) hookJudge(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(r.Root(), judgeseed.HookFileName)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestJudgeRun_EachDirectiveSavesItsResult(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "run", "--config", "execution-queue.judge-starts-per-hour=100")

	outcomes := []struct {
		tag, directive string
		want           followuplist.FollowUpOutcome
	}{
		{"alpha", "close fixed", followuplist.FollowUpOutcomeFixed},
		{"bravo", "close obsolete", followuplist.FollowUpOutcomeObsolete},
		{"charlie", "close duplicate follow-up", followuplist.FollowUpOutcomeDuplicate},
		{"delta", "close duplicate unbuilt", followuplist.FollowUpOutcomeDuplicate},
		{"echo", "close duplicate backlog", followuplist.FollowUpOutcomeDuplicate},
		{"foxtrot", "ready estimate=6000 parts=2", followuplist.FollowUpOutcomeReady},
		{"golf", "backlog grilling", followuplist.FollowUpOutcomeBacklog},
	}
	for _, o := range outcomes {
		r.fileFollowUp(t, judgeseed.Demo, o.tag, o.directive)
	}
	question := r.fileFollowUp(t, judgeseed.Demo, "hotel", "ready-question")

	for _, o := range outcomes {
		if got := r.waitResult(t, o.tag); got.Outcome != o.want {
			t.Errorf("%q: outcome = %q, want %q", o.directive, got.Outcome, o.want)
		}
	}
	testutil.WaitFor(t, judgeWait, "the question of "+question, func() bool {
		for _, row := range r.followUps(t).Asking {
			if row.Address == question && row.Question != nil {
				return true
			}
		}
		return false
	})
}

// Apart from the other directives, which together with these pass the slow-test
// limit.
func TestJudgeRun_ResearchAndSplitDirectivesSaveTheirTickets(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "run")
	r.fileFollowUp(t, judgeseed.Demo, "india", "backlog research")
	r.fileFollowUp(t, judgeseed.Demo, "juliett", "ready files=big.go estimate=70000 parts=2")

	india := r.waitResult(t, "india")
	if india.Outcome != followuplist.FollowUpOutcomeBacklog {
		t.Errorf("india outcome = %q, want %q", india.Outcome, followuplist.FollowUpOutcomeBacklog)
	}
	juliett := r.waitResult(t, "juliett")
	if juliett.Outcome != followuplist.FollowUpOutcomeReady {
		t.Errorf("juliett outcome = %q, want %q", juliett.Outcome, followuplist.FollowUpOutcomeReady)
	}

	research := india.Ticket
	id, ok := strings.CutPrefix(research, judgeseed.Demo+":"+judgeseed.Backlog+"/")
	moved, _ := filepath.Glob(filepath.Join(r.demoDir(), judgeseed.Backlog, "issues", id+"-*.md"))
	if !ok || len(moved) != 1 {
		t.Fatalf("research ticket %q is not in %s: %q", research, judgeseed.Backlog, moved)
	}
	if ticket, err := schema.ParseTicket(moved[0]); err != nil || ticket.Type != schema.TicketType("research") {
		t.Errorf("research ticket type = %q, %v, want research", ticket.Type, err)
	}

	path, first := r.readyTicket(t, juliett)
	var chained []schema.Ticket
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.md"))
	for _, file := range files {
		ticket, err := schema.ParseTicket(file)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(ticket.BlockedBy, first.ID) {
			chained = append(chained, ticket)
		}
	}
	if len(chained) != 1 {
		t.Fatalf("tickets chained to %s = %d, want 1", first.ID, len(chained))
	}
	if total := first.ExpectedContextWindow + chained[0].ExpectedContextWindow; total <= ticketspec.SplitLimitTokens {
		t.Errorf("the two parts total %d, want over %d", total, ticketspec.SplitLimitTokens)
	}
}

func TestJudgeRun_ARefusedSubmitIsFollowedByASavedResult(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "run")
	address := r.fileFollowUp(t, judgeseed.Demo, "alpha", "close fixed")
	r.hookJudge(t, address+" "+judgeplay.HookRefuse)

	if got := r.waitResult(t, "alpha"); got.Outcome != followuplist.FollowUpOutcomeFixed {
		t.Errorf("outcome = %q, want fixed", got.Outcome)
	}
	// The result can show before the judge has recorded the reply to its submit.
	var refused []bool
	testutil.WaitFor(t, judgeWait, "the end of the judge's record", func() bool {
		var ended bool
		refused, ended = r.submits(t, "alpha")
		return ended
	})
	if want := []bool{true, false}; !slices.Equal(refused, want) {
		t.Errorf("submits refused = %v, want %v", refused, want)
	}
}

// submits reads the record of the judge of the follow-up filed with tag: whether
// each of its submits was refused, and whether the record has ended.
func (r *running) submits(t *testing.T, tag string) (refused []bool, ended bool) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(r.Root(), judgeseed.RecordDirName, "*.jsonl"))
	var record string
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		// The assignment the judge read holds the follow-up's Problem.
		if strings.Contains(string(raw), tag+" export misbehaves") {
			record = string(raw)
		}
	}
	for line := range strings.SplitSeq(record, "\n") {
		var e judgeplay.Event
		// The last line may be half written.
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		switch e.Name {
		case "submit_result":
			refused = append(refused, e.IsError)
		case judgeplay.EventEnd:
			ended = true
		}
	}
	return refused, ended
}

// describeFollowUps names the addresses of the last list a wait read, next to
// the held and failed addresses it expected.
func describeFollowUps(l followuplist.FollowUpList, held, failed string) string {
	rows := func(rs []followuplist.FollowUpRow) []string {
		out := []string{}
		for _, r := range rs {
			out = append(out, r.Address)
		}
		return out
	}
	results := []string{}
	for _, r := range l.Results {
		results = append(results, r.Address)
	}
	return fmt.Sprintf("want held %s judging and failed %s failed; last list: judging=%v failed=%v waiting=%v results=%v",
		held, failed, rows(l.Judging), rows(l.Failed), rows(l.Waiting), results)
}

func TestDescribeFollowUps(t *testing.T) {
	t.Parallel()
	l := followuplist.FollowUpList{
		Judging: []followuplist.FollowUpRow{{Address: "p:follow-ups/1"}},
		Waiting: []followuplist.FollowUpRow{{Address: "p:follow-ups/3"}, {Address: "p:follow-ups/4"}},
		Results: []followuplist.FollowUpResult{{Address: "p:follow-ups/5"}},
	}
	want := "want held p:follow-ups/1 judging and failed p:follow-ups/2 failed; last list: judging=[p:follow-ups/1] failed=[] waiting=[p:follow-ups/3 p:follow-ups/4] results=[p:follow-ups/5]"
	if got := describeFollowUps(l, "p:follow-ups/1", "p:follow-ups/2"); got != want {
		t.Errorf("describeFollowUps =\n%s\nwant\n%s", got, want)
	}
}

func TestJudgeRun_HookedJudgeHoldsAndAFailureRetries(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "run")
	// A Judge reads the hook file as it starts, and starts as soon as its
	// follow-up is filed. So the hook names the next two ids before they are
	// filed; hooking after the filing lets the held Judge close its follow-up
	// first.
	nextHeld, nextFailed := judgeseed.Demo+":follow-ups/1003", judgeseed.Demo+":follow-ups/1004"
	hook := r.hookJudge(t, nextHeld+" hold", nextFailed+" fail")
	held := r.fileFollowUp(t, judgeseed.Demo, "alpha", "close fixed")
	failed := r.fileFollowUp(t, judgeseed.Demo, "bravo", "close obsolete")
	if held != nextHeld || failed != nextFailed {
		t.Fatalf("filed %s and %s, the hook names %s and %s", held, failed, nextHeld, nextFailed)
	}

	var last followuplist.FollowUpList
	if !testutil.Poll(judgeWait, 10*time.Millisecond, func() bool {
		last = r.followUps(t)
		return len(last.Judging) == 1 && last.Judging[0].Address == held && len(last.Failed) == 1 && last.Failed[0].Address == failed
	}) {
		t.Fatalf("timed out waiting for one judging and one failed follow-up; %s", describeFollowUps(last, held, failed))
	}
	if _, ok := r.resultOf(t, "alpha"); ok {
		t.Errorf("the held judge saved a result")
	}

	if err := os.Remove(hook); err != nil {
		t.Fatal(err)
	}
	r.Gx(t, "server", "judges", "retry", failed)
	if got := r.waitResult(t, "bravo"); got.Outcome != followuplist.FollowUpOutcomeObsolete {
		t.Errorf("retried outcome = %q, want obsolete", got.Outcome)
	}
}

func TestJudgeRun_NotesHasNoCommitAndSideGetsABacklog(t *testing.T) {
	t.Parallel()
	r := startWith(t, "judge", nil, "--shape", "run")
	r.fileFollowUp(t, judgeseed.Notes, "alpha", "ready")
	r.fileFollowUp(t, judgeseed.Side, "bravo", "backlog research")

	if got := r.waitResult(t, "alpha"); got.Outcome != followuplist.FollowUpOutcomeReady {
		t.Errorf("notes outcome = %q, want ready", got.Outcome)
	}
	got := r.waitResult(t, "bravo")
	if got.Outcome != followuplist.FollowUpOutcomeBacklog {
		t.Errorf("side outcome = %q, want backlog", got.Outcome)
	}
	if got.Ticket == "" {
		t.Errorf("side result has no backlog ticket: %+v", got)
	}
	// The ticket is in the epic the judge made, which has the epic's own file.
	epic, _, _ := strings.Cut(strings.TrimPrefix(got.Ticket, judgeseed.Side+":"), "/")
	if _, err := os.Stat(filepath.Join(r.Root(), "data", "gx", "tickets", judgeseed.Side, epic, "ticket.md")); err != nil {
		t.Errorf("side has no default Backlog epic %q: %v", epic, err)
	}
}
