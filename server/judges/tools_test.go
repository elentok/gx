package judges_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func (r rig) tools(t *testing.T, address tickets.Address) wirejudges.Tools {
	t.Helper()
	got, err := r.h.Client.Judges.Tools(context.Background(), address.String())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (r rig) isReady(t *testing.T, address tickets.Address) bool {
	t.Helper()
	ready, err := r.judges.Records.IsReady(address)
	if err != nil {
		t.Fatal(err)
	}
	return ready
}

func TestTools_ListGitHistoryOnlyForAProjectWithGit(t *testing.T) {
	base := []string{"read_assignment", "submit_result", "open_ticket"}
	for name, c := range map[string]struct {
		seed func(t *testing.T, store string)
		want []string
	}{
		"git": {func(t *testing.T, store string) {
			servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
		}, append(slices.Clone(base), "git_history")},
		"no git": {nil, base},
	} {
		t.Run(name, func(t *testing.T) {
			r := start(t, func(store string) {
				if c.seed != nil {
					c.seed(t, store)
				}
			})
			r.create(t, judge, "")

			got := r.tools(t, judge)

			if got.Refused || !slices.Equal(got.Tools, c.want) {
				t.Errorf("got %+v, want the tools %v", got, c.want)
			}
		})
	}
}

func TestReady_IsRecordedOnTheJudge(t *testing.T) {
	r := start(t, nil)
	r.create(t, judge, "")
	if r.isReady(t, judge) {
		t.Fatal("a new judge is ready")
	}

	got, err := r.h.Client.Judges.Ready(context.Background(), judge.String())

	if err != nil || got.Refused {
		t.Fatalf("got %+v, err = %v", got, err)
	}
	if !r.isReady(t, judge) {
		t.Error("the ready call was not recorded")
	}
}

func TestToolsAndReady_RefuseAnUnknownJudge(t *testing.T) {
	r := start(t, nil)

	if got := r.tools(t, judge); got.Reason != wirejudges.ReasonUnknownJudge || len(got.Tools) > 0 {
		t.Errorf("tools = %+v, want an unknown-judge refusal", got)
	}
	got, err := r.h.Client.Judges.Ready(context.Background(), judge.String())
	if err != nil || got.Reason != wirejudges.ReasonUnknownJudge {
		t.Errorf("ready = %+v, err = %v, want an unknown-judge refusal", got, err)
	}
	if r.isReady(t, judge) {
		t.Error("an unknown judge is ready")
	}
}

// current makes address the current judge of the follow-up.
func (r rig) current(t *testing.T, address tickets.Address) {
	t.Helper()
	err := schema.UpdateTicket(judgedPath(r.h.TicketStore), func(tk *schema.Ticket) {
		tk.CurrentJudge = address.String()
		tk.JudgeState = schema.JudgeStateJudging
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (r rig) submit(t *testing.T, address, followUp tickets.Address, result wirejudges.Result) wirejudges.Submit {
	t.Helper()
	got, err := r.h.Client.Judges.Submit(context.Background(), wirejudges.SubmitRequest{
		Judge: address.String(), FollowUp: followUp.String(), Result: result,
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (r rig) accept(t *testing.T, address, followUp tickets.Address, result wirejudges.Result) {
	t.Helper()
	if got := r.submit(t, address, followUp, result); got.Refused {
		t.Fatalf("submit by %s refused: %s", address, got.Message)
	}
}

// judgeTicket writes judge's one-off, which an accepted submit finishes, and
// returns a read of it.
func (r rig) judgeTicket(t *testing.T) func() schema.Ticket {
	t.Helper()
	write(t, r.h.TicketStore, judge.Epic, judge.ID, "judge", servertest.TicketOpts{Type: "judge"})
	return func() schema.Ticket {
		t.Helper()
		tk, err := schema.ParseTicket(filepath.Join(r.h.TicketStore, judge.Project, judge.Epic, "issues", "01-judge.md"))
		if err != nil {
			t.Fatal(err)
		}
		return tk
	}
}

// saved is the follow-up's ticket and the results in its log.
func (r rig) saved(t *testing.T) (schema.Ticket, []ticketlog.LogEvent) {
	t.Helper()
	path := judgedPath(r.h.TicketStore)
	moved, err := filepath.Glob(filepath.Join(r.h.TicketStore, "proj", "backlog", "issues", "*-judged.md"))
	if err != nil {
		t.Fatal(err)
	}
	if moved = append(moved, archivedPaths(t, r.h.TicketStore)...); len(moved) == 1 {
		path = moved[0]
	}
	tk, err := schema.ParseTicket(path)
	if err != nil {
		t.Fatal(err)
	}
	events, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	return tk, slices.DeleteFunc(events, func(e ticketlog.LogEvent) bool { return e.Type != ticketlog.EventJudgeResult })
}

func closeAs(reason wirejudges.CloseReason) wirejudges.Result {
	return wirejudges.Result{Result: wirejudges.ResultClose, Evidence: "abc1234", CloseReason: reason}
}

func TestSubmit_SavesTheResultOnTheFollowUp(t *testing.T) {
	parts := []wirejudges.Part{
		{Title: "first", Body: partBody(strings.Repeat("b", ticketlog.MaxLogTextChars+1), "- the code"), Estimate: 3000, Files: []string{"a.go", "b.go"}},
		{Title: "second", Body: passingBody, Estimate: 4000, Files: []string{"b.go", "c.go"}, BlockedBy: []int{1}},
	}
	for name, c := range map[string]struct {
		result   wirejudges.Result
		state    schema.JudgeState
		kind     schema.JudgeResult
		estimate int
		files    []string
	}{
		"fixed":     {closeAs(wirejudges.CloseFixed), schema.JudgeStateResult, schema.JudgeResultClosedFixed, 0, nil},
		"obsolete":  {closeAs(wirejudges.CloseObsolete), schema.JudgeStateResult, schema.JudgeResultClosedObsolete, 0, nil},
		"duplicate": {duplicateOf(olderFollowUp), schema.JudgeStateResult, schema.JudgeResultClosedDuplicate, 0, nil},
		"ready": {
			readyResult(func(res *wirejudges.Result) { res.Parts = parts }),
			schema.JudgeStateResult, schema.JudgeResultReady, 7000, []string{"a.go", "b.go", "c.go"},
		},
		"ready question": {
			questionResult(func(res *wirejudges.Result) { res.Parts = parts }),
			schema.JudgeStateAsking, schema.JudgeResultQuestion, 7000, []string{"a.go", "b.go", "c.go"},
		},
		"backlog": {backlogResult(""), schema.JudgeStateResult, schema.JudgeResultBacklog, 0, nil},
	} {
		t.Run(name, func(t *testing.T) {
			r := start(t, seedOlder(t))
			r.create(t, judge, "")
			r.current(t, judge)
			judgeTicket := r.judgeTicket(t)
			r.all(t, judge)

			got := r.submit(t, judge, judged, c.result)

			if got.Refused {
				t.Fatalf("refused: %s", got.Message)
			}
			if j := judgeTicket(); j.IterationStatus != schema.IterationStatusFinished || j.IterationFinishedAt.IsZero() {
				t.Errorf("judge ticket: iteration status %q at %v, want finished with its time", j.IterationStatus, j.IterationFinishedAt)
			}
			tk, events := r.saved(t)
			if tk.JudgeState != c.state || tk.JudgeResult != c.kind || tk.PlainEstimate != c.estimate ||
				!slices.Equal(tk.Files, c.files) || tk.CurrentJudge != judge.String() {
				t.Errorf("follow-up: state %q, result %q, estimate %d, files %q, judge %q; want %q, %q, %d, %q, %q",
					tk.JudgeState, tk.JudgeResult, tk.PlainEstimate, tk.Files, tk.CurrentJudge,
					c.state, c.kind, c.estimate, c.files, judge)
			}
			if len(events) != 1 || events[0].By != judge.String() {
				t.Fatalf("log = %+v, want one result by %s", events, judge)
			}
			var logged wirejudges.Result
			if err := json.Unmarshal(events[0].Result, &logged); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(logged, c.result) {
				t.Errorf("logged %+v, want the whole result %+v", logged, c.result)
			}
		})
	}
}

func TestSubmit_IsRefusedWithTheReason(t *testing.T) {
	other := tickets.Address{Project: "proj", Epic: "follow-ups", ID: "06"}
	good := closeAs(wirejudges.CloseObsolete)
	for name, c := range map[string]struct {
		judge, followUp tickets.Address
		// current is the follow-up's current judge, zero for none.
		current tickets.Address
		result  wirejudges.Result
		reason  string
	}{
		"an unknown judge":   {judge: other, followUp: judged, current: judge, result: good, reason: wirejudges.ReasonUnknownJudge},
		"another follow-up":  {judge: judge, followUp: other, current: judge, result: good, reason: wirejudges.ReasonWrongFollowUp},
		"no current judge":   {judge: judge, followUp: judged, result: good, reason: wirejudges.ReasonNotCurrent},
		"another is current": {judge: judge, followUp: judged, current: other, result: good, reason: wirejudges.ReasonNotCurrent},
	} {
		t.Run(name, func(t *testing.T) {
			r := start(t, nil)
			r.create(t, judge, "")
			if c.current != (tickets.Address{}) {
				r.current(t, c.current)
			}

			got := r.submit(t, c.judge, c.followUp, c.result)

			if !got.Refused || got.Reason != c.reason || got.Message == "" {
				t.Errorf("got %+v, want a %s refusal", got, c.reason)
			}
			if tk, events := r.saved(t); tk.JudgeResult != "" || len(events) > 0 {
				t.Errorf("saved result %q, log %+v; want nothing saved", tk.JudgeResult, events)
			}
		})
	}
}

func TestSubmit_RefusesASecondResult(t *testing.T) {
	r := start(t, nil)
	r.create(t, judge, "")
	r.current(t, judge)
	r.judgeTicket(t)
	r.all(t, judge)
	if got := r.submit(t, judge, judged, closeAs(wirejudges.CloseFixed)); got.Refused {
		t.Fatalf("first submit refused: %s", got.Message)
	}

	got := r.submit(t, judge, judged, closeAs(wirejudges.CloseObsolete))

	if !got.Refused || got.Reason != wirejudges.ReasonAlreadySubmitted || got.Message == "" {
		t.Errorf("got %+v, want an already-submitted refusal", got)
	}
	if tk, events := r.saved(t); tk.JudgeResult != schema.JudgeResultClosedFixed || len(events) != 1 {
		t.Errorf("result %q, %d logged; want the first one only", tk.JudgeResult, len(events))
	}
}

func TestSubmit_RefusesAFollowUpThatIsGone(t *testing.T) {
	r := start(t, nil)
	r.create(t, judge, "")
	if err := os.Remove(judgedPath(r.h.TicketStore)); err != nil {
		t.Fatal(err)
	}

	got := r.submit(t, judge, judged, closeAs(wirejudges.CloseFixed))

	if !got.Refused || got.Reason != wirejudges.ReasonNotCurrent || got.Message == "" {
		t.Errorf("got %+v, want a not-current refusal", got)
	}
}
