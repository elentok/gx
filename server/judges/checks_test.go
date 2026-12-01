package judges_test

import (
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets/schema"
)

const (
	olderFollowUp = "proj:follow-ups/01"
	newerFollowUp = "proj:follow-ups/07"
)

// seedOlder writes the follow-up a duplicate of the judged one can name.
func seedOlder(t *testing.T) func(store string) {
	return func(store string) {
		write(t, store, "follow-ups", "01", "older", servertest.TicketOpts{CreatedAt: "2026-03-01T00:00:00Z"})
	}
}

func duplicateOf(address string) wirejudges.Result {
	res := closeAs(wirejudges.CloseDuplicate)
	res.DuplicateOf = address
	return res
}

func readyResult(edit ...func(*wirejudges.Result)) wirejudges.Result {
	res := wirejudges.Result{
		Result: wirejudges.ResultReady, Evidence: "e",
		Parts: []wirejudges.Part{
			{Title: "first", Body: "body", Estimate: 3000, Files: []string{"a.go"}},
			{Title: "second", Body: "body", Estimate: 4000, Files: []string{"b.go"}, BlockedBy: []int{1}},
		},
	}
	for _, e := range edit {
		e(&res)
	}
	return res
}

func questionResult(edit ...func(*wirejudges.Result)) wirejudges.Result {
	res := readyResult()
	res.Result = wirejudges.ResultReadyQuestion
	res.Question = &wirejudges.Question{Text: "which?", Options: []string{"a", "b"}, Recommended: "a"}
	for _, e := range edit {
		e(&res)
	}
	return res
}

func backlogResult(name string, edit ...func(*wirejudges.Result)) wirejudges.Result {
	res := wirejudges.Result{
		Result: wirejudges.ResultBacklog, Evidence: "e", BacklogType: wirejudges.BacklogResearch,
		Backlog: name, OpenQuestions: []string{"which store?"},
	}
	for _, e := range edit {
		e(&res)
	}
	return res
}

func TestSubmit_IsRefusedUntilEveryPartIsRead(t *testing.T) {
	r := start(t, func(store string) {
		appendFile(t, judgedPath(store), strings.Repeat("a line\n", 10_000))
	})
	r.create(t, judge, "")
	r.current(t, judge)
	r.judgeTicket(t)
	refused := func(want string) {
		t.Helper()
		got := r.submit(t, judge, judged, closeAs(wirejudges.CloseFixed))
		if !got.Refused || got.Reason != wirejudges.ReasonBadResult || got.Message != want {
			t.Errorf("got %+v, want the refusal %q", got, want)
		}
	}

	refused("read every part of your assignment first, from part 1")
	r.part(t, judge, 2)
	refused("read every part of your assignment first, from part 1")
	r.part(t, judge, 1)

	if got := r.submit(t, judge, judged, closeAs(wirejudges.CloseFixed)); got.Refused {
		t.Errorf("refused after every part was read: %s", got.Message)
	}
}

type broken struct {
	result wirejudges.Result
	want   []string
}

// wantRefusals submits each broken result in one session, which saves nothing,
// then expects valid to be accepted.
func wantRefusals(t *testing.T, r rig, cases map[string]broken, valid wirejudges.Result) {
	t.Helper()
	r.create(t, judge, "")
	r.current(t, judge)
	judgeTicket := r.judgeTicket(t)
	r.all(t, judge)
	before, err := os.ReadFile(judgedPath(r.h.TicketStore))
	if err != nil {
		t.Fatal(err)
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := r.submit(t, judge, judged, c.result)

			if want := strings.Join(c.want, "\n"); !got.Refused || got.Reason != wirejudges.ReasonBadResult || got.Message != want {
				t.Errorf("got %+v, want the refusal %q", got, want)
			}
			after, err := os.ReadFile(judgedPath(r.h.TicketStore))
			if err != nil {
				t.Fatal(err)
			}
			if _, events := r.saved(t); string(after) != string(before) || len(events) > 0 {
				t.Errorf("follow-up = %s, log %+v; want it unchanged", after, events)
			}
			if status := judgeTicket().IterationStatus; status != "" {
				t.Errorf("judge iteration status = %q, want the judge unchanged", status)
			}
		})
	}

	if got := r.submit(t, judge, judged, valid); got.Refused {
		t.Fatalf("valid result refused: %s", got.Message)
	}
	if status := judgeTicket().IterationStatus; status != schema.IterationStatusFinished {
		t.Errorf("judge iteration status = %q, want finished", status)
	}
}

func TestSubmit_RefusesEachBrokenRule(t *testing.T) {
	r := start(t, func(store string) {
		seedOlder(t)(store)
		write(t, store, "follow-ups", "07", "newer", servertest.TicketOpts{CreatedAt: "2026-03-09T00:00:00Z"})
		write(t, store, "later", "01", "backlog-ticket", servertest.TicketOpts{})
		backlog(t, store, "later")
	})
	const unlisted = "`duplicateOf` must be an address from the lists in your assignment"
	foreign := func(field, kind string) string { return "`" + field + "` does not belong to a " + kind + " result" }

	wantRefusals(t, r, map[string]broken{
		"an unknown kind": {wirejudges.Result{Result: "maybe", Evidence: "e"}, []string{`unknown result "maybe"`}},
		"no evidence": {
			wirejudges.Result{Result: wirejudges.ResultClose, Evidence: " \n", CloseReason: wirejudges.CloseFixed},
			[]string{"`evidence` is empty"},
		},
		"a close with other fields": {
			wirejudges.Result{
				Result: wirejudges.ResultClose, Evidence: "e", CloseReason: wirejudges.CloseFixed,
				Parts: readyResult().Parts, SameCause: olderFollowUp, Decisions: []string{"d"},
				Question: questionResult().Question, BacklogType: wirejudges.BacklogResearch,
				Backlog: "later", OpenQuestions: []string{"q"},
			},
			[]string{
				foreign("parts", "close"), foreign("sameCause", "close"), foreign("decisions", "close"),
				foreign("question", "close"), foreign("backlogType", "close"), foreign("backlog", "close"),
				foreign("openQuestions", "close"),
			},
		},
		"a ready with other fields": {
			readyResult(func(res *wirejudges.Result) {
				res.CloseReason, res.DuplicateOf = wirejudges.CloseFixed, olderFollowUp
				res.Question = questionResult().Question
			}),
			[]string{foreign("closeReason", "ready"), foreign("duplicateOf", "ready"), foreign("question", "ready")},
		},
		"a ready question with other fields": {
			questionResult(func(res *wirejudges.Result) { res.Backlog = "later" }),
			[]string{foreign("backlog", "ready_question")},
		},
		"a backlog with other fields": {
			backlogResult("later", func(res *wirejudges.Result) { res.SameCause = olderFollowUp }),
			[]string{foreign("sameCause", "backlog")},
		},
		"no close reason":         {closeAs(""), []string{"a close needs `closeReason`: fixed, obsolete or duplicate"}},
		"an unknown close reason": {closeAs("bored"), []string{`unknown close reason "bored": use fixed, obsolete or duplicate`}},
		"a duplicate of nothing":  {duplicateOf(""), []string{unlisted}},
		"an unlisted duplicate":   {duplicateOf("proj:follow-ups/99"), []string{unlisted}},
		"a newer duplicate":       {duplicateOf(newerFollowUp), []string{unlisted}},
		"a duplicate of itself":   {duplicateOf(judged.String()), []string{unlisted}},
		"an address without a duplicate": {
			wirejudges.Result{
				Result: wirejudges.ResultClose, Evidence: "e", CloseReason: wirejudges.CloseFixed,
				DuplicateOf: olderFollowUp,
			},
			[]string{"`duplicateOf` is only for a duplicate"},
		},
		"a ready without parts": {
			readyResult(func(res *wirejudges.Result) { res.Parts = nil }),
			[]string{"a ready result needs at least one part"},
		},
		"a ready question without parts": {
			questionResult(func(res *wirejudges.Result) { res.Parts = nil }),
			[]string{"a ready_question result needs at least one part"},
		},
		"an empty part": {
			readyResult(func(res *wirejudges.Result) { res.Parts = []wirejudges.Part{{Title: " ", Body: "\n"}} }),
			[]string{
				"part 1: `title` is empty", "part 1: `body` is empty",
				"part 1: `estimate` must be a positive number of tokens", "part 1: `files` is empty",
			},
		},
		"blockers that are not earlier parts": {
			readyResult(func(res *wirejudges.Result) {
				res.Parts[0].BlockedBy = []int{1}
				res.Parts[1].BlockedBy = []int{0, 3}
			}),
			[]string{
				"part 1: blocker 1 is not an earlier part",
				"part 2: blocker 0 is not an earlier part", "part 2: blocker 3 is not an earlier part",
			},
		},
		"a ready question without a question": {
			questionResult(func(res *wirejudges.Result) { res.Question = nil }),
			[]string{"a ready_question result needs `question`"},
		},
		"a question without text and with one option": {
			questionResult(func(res *wirejudges.Result) {
				res.Question = &wirejudges.Question{Options: []string{"a"}, Recommended: "a"}
			}),
			[]string{"`question.text` is empty", "`question.options` needs 2 to 4 options"},
		},
		"a question with five options": {
			questionResult(func(res *wirejudges.Result) { res.Question.Options = []string{"a", "b", "c", "d", "e"} }),
			[]string{"`question.options` needs 2 to 4 options"},
		},
		"a recommendation outside the options": {
			questionResult(func(res *wirejudges.Result) { res.Question.Recommended = "c" }),
			[]string{"`question.recommended` must be one of the options, word for word"},
		},
		"a backlog without type and questions": {
			backlogResult("later", func(res *wirejudges.Result) { res.BacklogType, res.OpenQuestions = "", nil }),
			[]string{"`backlogType` must be grilling or research", "a backlog result needs `openQuestions`"},
		},
		"an unknown backlog type": {
			backlogResult("later", func(res *wirejudges.Result) { res.BacklogType = "task" }),
			[]string{"`backlogType` must be grilling or research"},
		},
		"no backlog name":         {backlogResult(""), []string{"`backlog` must be one of: later"}},
		"an unknown backlog name": {backlogResult("soon"), []string{"`backlog` must be one of: later"}},
		"every reason at once": {
			wirejudges.Result{Result: wirejudges.ResultClose},
			[]string{"`evidence` is empty", "a close needs `closeReason`: fixed, obsolete or duplicate"},
		},
	}, backlogResult("later"))
}

func TestSubmit_RefusesABacklogNameWhenTheProjectHasNoBacklog(t *testing.T) {
	wantRefusals(t, start(t, nil), map[string]broken{
		"a name": {backlogResult("later"), []string{"`backlog` must be empty: the project has no Backlog"}},
	}, backlogResult(""))
}
