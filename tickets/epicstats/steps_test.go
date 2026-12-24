package epicstats

import (
	"maps"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func TestSumEpicSplitsPartsByTypeAndParent(t *testing.T) {
	tok := func(n int64) *int64 { return &n }
	str := func(s string) *string { return &s }
	done := func(num int, id, typ string, parent *string, cost float64, secs int) tickets.Ticket {
		return tickets.Ticket{Number: num, Identifier: id, Type: typ, Parent: parent, Status: "done", TotalTokens: tok(10), ActualCost: cost, ElapsedTime: secs}
	}
	e := tickets.Epic{Tickets: []tickets.Ticket{
		done(1, "01", "implement", nil, 1, 10),
		done(2, "02", "code-review", nil, 2, 20),
		done(2, "02a", "implement", str("02"), 3, 30),
		done(3, "03", "verify", nil, 4, 40),
		done(3, "03a", "implement", str("03"), 5, 50),
		done(4, "04", "merge", nil, 6, 60),
		done(5, "05", "judge", nil, 7, 70),
	}}
	stats := SumEpic(e)
	s := stats.Steps
	got := map[string]float64{
		"impl": s.Implementation.Cost, "review": s.CodeReview.Cost, "reviewfix": s.CodeReviewFixes.Cost,
		"verify": s.Verify.Cost, "verifyfix": s.VerifyFixes.Cost, "merge": s.Merge.Cost,
	}
	want := map[string]float64{"impl": 1, "review": 2, "reviewfix": 3, "verify": 4, "verifyfix": 5, "merge": 6}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s cost = %v, want %v", k, got[k], w)
		}
	}
	if s.CIFix != nil || s.ConflictResolution != nil {
		t.Errorf("parts with no ticket must be nil: %+v", s)
	}
	if _, ok := stats.Fields()["impl_step_stats"]; !ok {
		t.Error("Fields must carry impl_step_stats")
	}
}

func TestPartOfGivesTheCollectorTheCardsStepKeys(t *testing.T) {
	str := func(s string) *string { return &s }
	e := tickets.Epic{Tickets: []tickets.Ticket{
		{Number: 1, Identifier: "01", Type: "implement"},
		{Number: 2, Identifier: "02", Type: "code-review"},
		{Number: 2, Identifier: "02a", Type: "implement", Parent: str("02")},
		{Number: 3, Identifier: "03", Type: "verify"},
		{Number: 3, Identifier: "03a", Type: "implement", Parent: str("03")},
		{Number: 4, Identifier: "04", Type: "judge"},
		{Number: 5, Identifier: "05", Type: "mock-review"},
	}}
	parents := e.ForkParents()
	want := []string{"implementation", "code_review", "code_review_fixes", "verify", "verify_fixes", "", "code_review"}
	for i, tk := range e.Tickets {
		key := ""
		if part, ok := PartOf(parents, tk); ok {
			key = StepKey(part)
		}
		if key != want[i] {
			t.Errorf("ticket %s key = %q, want %q", tk.Identifier, key, want[i])
		}
	}
}

func TestSumEpicMergesModelSplits(t *testing.T) {
	tok := int64(1)
	impl := func(id string, models schema.ModelCosts) tickets.Ticket {
		return tickets.Ticket{Identifier: id, Type: "implement", Status: "done", TotalTokens: &tok, ActualCost: 3, ModelCosts: models}
	}
	s := SumEpic(tickets.Epic{Tickets: []tickets.Ticket{
		impl("01", schema.ModelCosts{"opus": 2, "haiku": 1}),
		impl("02", schema.ModelCosts{"opus": 3}),
		impl("03", nil),
	}}).Steps
	if want := (schema.ModelCosts{"opus": 5, "haiku": 1}); !maps.Equal(s.Implementation.Models, want) {
		t.Errorf("models = %v, want %v", s.Implementation.Models, want)
	}
}
