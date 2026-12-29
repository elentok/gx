package webflows

import (
	"encoding/json"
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

// Large: a real judge run could save the research ticket with no type, or a split chain under the split limit;
// only the files it writes show it.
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
	// A Judge reads the hook file as it starts, and starts as soon as its
	// follow-up is filed. So the hook names the next id before it is filed.
	next := judgeseed.Demo + ":follow-ups/1003"
	r.hookJudge(t, next+" "+judgeplay.HookRefuse)
	if address := r.fileFollowUp(t, judgeseed.Demo, "alpha", "close fixed"); address != next {
		t.Fatalf("filed %s, the hook names %s", address, next)
	}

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
