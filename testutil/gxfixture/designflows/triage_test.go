package designflows

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake/triageplay"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/triage"
)

// The backlog-count variants of route differ in the new-backlog card: three options
// with some backlog, two with none, and none at all (a decided filing) at 12.
func TestTriageScenario_RouteVariantsShowTheNewBacklogCardTheSpecNames(t *testing.T) {
	t.Parallel()
	for _, w := range []struct {
		shape   string
		options int // of the first question of round 1; zero: no new-backlog question
		decided string
	}{
		{"route", 3, ""},
		{"route-no-backlog", 2, ""},
		{"route-12-backlogs", 0, "Which backlog does it go to?"},
	} {
		t.Run(w.shape, func(t *testing.T) {
			t.Parallel()
			r := startWith(t, "triage", nil, "--shape", w.shape)
			var rec struct {
				Rounds  []triage.Round   `json:"rounds"`
				Decided []triage.Decided `json:"decided"`
			}
			if !testutil.Poll(40*time.Second, 500*time.Millisecond, func() bool {
				rec.Rounds, rec.Decided = nil, nil
				return json.Unmarshal([]byte(r.Gx(t, "tickets", "triage", "show", "--project", project, "--json")), &rec) == nil && len(rec.Rounds) > 0
			}) {
				t.Fatal("no round was saved")
			}
			first := rec.Rounds[0].Questions[0]
			if got := first.ID == triageplay.NewBacklogQuestionID; got != (w.options > 0) || (got && len(first.Options) != w.options) {
				t.Errorf("first question %q with options %v, want a new-backlog question of %d options (0: none)", first.ID, first.Options, w.options)
			}
			if w.decided != "" && !slices.ContainsFunc(rec.Decided, func(d triage.Decided) bool { return d.Question == w.decided }) {
				t.Errorf("decided = %+v, want %q", rec.Decided, w.decided)
			}
		})
	}
}

func currentStep(v ops.TriageView) string {
	for _, s := range v.Steps {
		if s.State == wire.MapStepCurrent {
			return string(s.Step)
		}
	}
	return ""
}

func (r *running) epicList(t *testing.T) wire.EpicList {
	t.Helper()
	var list wire.EpicList
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "epics", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

func (r *running) triageView(t *testing.T) ops.TriageView {
	t.Helper()
	var v ops.TriageView
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "triage", "show", project, "--json")), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// waitTriage polls the shown Triage until ok holds and returns that view.
func (r *running) waitTriage(t *testing.T, what string, ok func(v ops.TriageView) bool) ops.TriageView {
	t.Helper()
	var v ops.TriageView
	if !testutil.Poll(60*time.Second, 500*time.Millisecond, func() bool {
		v = r.triageView(t)
		return ok(v)
	}) {
		t.Fatalf("waiting for %s: state %q step %q, %d open questions, rows %+v", what, v.State, currentStep(v), v.OpenQuestions, v.Rows)
	}
	return v
}

// waitNoSession polls until none of the project's Triage sessions is working.
// The card cannot say: at Approve it reads "waiting for you" while the Plan
// session still prints its run-end line.
func (r *running) waitNoSession(t *testing.T) {
	t.Helper()
	if !testutil.Poll(60*time.Second, 250*time.Millisecond, func() bool {
		for _, s := range r.sessionsOf(t) {
			if s.Flow == string(tickets.FlowTriage) && s.FlowKey == project && s.Status.State == wire.SessionWorking {
				return false
			}
		}
		return true
	}) {
		t.Fatal("the Triage session never ended")
	}
}

func TestTriageScenario_JourneyRunsFromStartToDoneWithOneRetry(t *testing.T) {
	t.Parallel()
	r := startWith(t, "triage", nil, "--shape", "journey", "--auto-advance-delay", "100ms")
	r.Gx(t, "server", "triage", "open", project)

	// Verify takes two sessions: the fake saves three verdicts per session. With
	// no backlog seeded, Route proposes one and round 1 waits on three questions.
	v := r.waitTriage(t, "Route to end at Questions", func(v ops.TriageView) bool {
		return currentStep(v) == "questions" && v.OpenRound != nil
	})
	if v.OpenRound.Questions != 3 {
		t.Errorf("round 1 holds %d questions, want the new-backlog question and two asks", v.OpenRound.Questions)
	}

	// Answer the round and approve with the CLI. A person approving before the
	// session ends would also see the countdown advance that session into Write.
	r.waitNoSession(t)
	rev := func() string { return fmt.Sprint(r.triageView(t).Revision) }
	r.Gx(t, "tickets", "triage", "answer", "--project", project, "--question", triageplay.NewBacklogQuestionID, "--answer", "Create "+triageplay.NewBacklog)
	r.Gx(t, "tickets", "triage", "backlog", "--project", project, "--name", triageplay.NewBacklog, "--source", "agent", "--confirm")
	for _, id := range []string{"q1", "q4"} {
		r.Gx(t, "tickets", "triage", "answer", "--project", project, "--question", id, "--answer", "parser")
	}
	r.Gx(t, "tickets", "triage", "approve", "--project", project, "--revision", rev())
	// The CLI approve starts nothing: the chat runs Write itself, so open a session at step write.
	r.Gx(t, "server", "triage", "open", project, "--new")

	// The Write session leaves the scripted rows failed: the first fails before
	// its move and the fourth after it. The row filed under the new backlog is
	// written without a move.
	failedRows := map[string]string{
		project + ":follow-ups/01": triageplay.RefusalBeforeMove,
		project + ":follow-ups/04": triageplay.RefusalAfterMove,
	}
	v = r.waitTriage(t, "the Write session to end", func(v ops.TriageView) bool {
		failed, written := 0, 0
		for _, row := range v.Rows {
			switch row.WriteState {
			case "failed":
				failed++
			case "done":
				written++
			}
		}
		return failed == len(failedRows) && written == 3
	})
	// The last pass saves after the last row, so wait for the session to end
	// before retrying: a Retry while one is live starts no new session.
	r.waitNoSession(t)
	v = r.triageView(t)
	for _, row := range v.Rows {
		if want, scripted := failedRows[row.Address]; row.WriteState == "failed" && (!scripted || row.Refusal != want) {
			t.Errorf("failed row %s with refusal %q, want one of %v", row.Address, row.Refusal, failedRows)
		}
	}

	// Each Retry runs its own Write session; the Triage is done after the last.
	for address := range failedRows {
		r.Gx(t, "server", "triage", "retry", project, address, "--revision", fmt.Sprint(r.triageView(t).Revision))
		r.waitTriage(t, "the retry of "+address, func(v ops.TriageView) bool {
			for _, row := range v.Rows {
				if row.Address == address {
					return row.WriteState == "done"
				}
			}
			return false
		})
		r.waitNoSession(t)
	}
	v = r.waitTriage(t, "the Triage to be done", func(v ops.TriageView) bool { return v.State == ops.TriageDone })
	if v.Result == nil || v.Result.ReadyEpic != project+":triage-ready" {
		t.Fatalf("result = %+v, want a ready epic", v.Result)
	}
}
