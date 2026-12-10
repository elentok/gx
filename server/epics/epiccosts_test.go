package epics

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slices"
)

func TestBuildEpicCostsJoinsDesignAndSlices(t *testing.T) {
	secs := 60
	design := tickets.Epic{
		Name: "feat", IsMap: true, DesignStartedAt: time.Unix(0, 0), CompletedAt: time.Unix(600, 0),
		DesignStepStats: &schema.DesignStepStats{Spec: &schema.DesignStepStat{Seconds: &secs, Cost: 2, Tokens: 100}},
		Slices:          []slices.Entry{{Epic: "feat-impl", Title: "First"}},
	}
	tok := int64(50)
	added, removed := 900, 100
	impl := tickets.Epic{
		Name: "feat-impl", TotalTokens: &tok, ActualCost: 10, LinesAdded: &added, LinesRemoved: &removed,
		ImplStepStats: schema.ImplStepStats{
			Implementation:  &schema.ImplStepStat{Tickets: 2, Seconds: 30, Cost: 8},
			CodeReviewFixes: &schema.ImplStepStat{Tickets: 1, Seconds: 5, Cost: 2},
		},
	}
	got := buildEpicCosts("gx", impl, []tickets.Epic{design, impl}, time.Unix(1000, 0))
	if got.Address != "gx:feat" || got.Design == nil || len(got.Slices) != 1 {
		t.Fatalf("join failed: %+v", got)
	}
	if got.TotalCost != 12 || got.TotalAgentTime != 95 || got.TotalWallClock != 600 {
		t.Errorf("totals = %v %v %v", got.TotalCost, got.TotalAgentTime, got.TotalWallClock)
	}
	s := got.Slices[0]
	if s.Title != "First" || *s.ReworkRatio != 0.25 || *s.CostPer1kLines != 10 {
		t.Errorf("slice = %+v", s)
	}
	if !got.Design.Partial {
		t.Error("unmeasured design parts must set Partial")
	}
}

func TestDesignCostsListsTicketTypesUnderTickets(t *testing.T) {
	m := tickets.Epic{DesignStepStats: &schema.DesignStepStats{
		Tickets:     &schema.DesignStepStat{Cost: 3},
		TicketTypes: map[string]*schema.DesignStepStat{"research": {Cost: 2}, "grilling": {Cost: 1}},
	}}
	d := designCosts("gx:feat", m, time.Unix(0, 0))
	var keys []string
	for _, s := range d.Steps[1:4] {
		keys = append(keys, s.Key)
	}
	if want := "tickets tickets:grilling tickets:research"; strings.Join(keys, " ") != want {
		t.Errorf("keys = %v, want %s", keys, want)
	}
	if d.Cost != 3 {
		t.Errorf("cost = %v, the per-type rows must not be counted twice", d.Cost)
	}
}

func TestBuildEpicCostsCountsRetros(t *testing.T) {
	design := tickets.Epic{Name: "feat", IsMap: true, Slices: []slices.Entry{{Epic: "feat-impl"}}}
	tok := int64(50)
	impl := tickets.Epic{Name: "feat-impl", TotalTokens: &tok, ActualCost: 10}
	rt := int64(20)
	retro := func(epic, status string) tickets.Ticket {
		return tickets.Ticket{Status: status, Unique: oneoff.RetroKey("gx", epic), ElapsedTime: 30, ActualCost: 1, TotalTokens: &rt,
			ModelCosts: schema.ModelCosts{"haiku": 0.5, "opus": 1}}
	}
	oneOffs := tickets.Epic{Name: tickets.OneOffsEpic, Tickets: []tickets.Ticket{
		retro("feat", "done"), retro("feat-impl", "done"), retro("feat-impl", "cancelled"),
	}}
	archived := tickets.Epic{Name: tickets.ArchivedOneOffsEpic, Tickets: []tickets.Ticket{retro("feat-impl", "done")}}
	got := buildEpicCosts("gx", design, []tickets.Epic{design, impl, oneOffs, archived}, time.Unix(0, 0))
	stepOf := func(steps []wire.CostStep) wire.CostStep { return steps[len(steps)-1] }
	if d := stepOf(got.Design.Steps); d.Key != "retro" || *d.Tickets != 1 || *d.Cost != 1 {
		t.Errorf("design retro = %+v", d)
	}
	s := got.Slices[0]
	if r := stepOf(s.Steps); r.Key != "retro" || *r.Tickets != 2 || *r.Cost != 2 || *r.Seconds != 60 {
		t.Errorf("slice retro = %+v", r)
	}
	if m := stepOf(s.Steps).Models; !reflect.DeepEqual(m, []wire.ModelCost{{Model: "opus", Cost: 2}, {Model: "haiku", Cost: 1}}) {
		t.Errorf("slice retro models = %+v", m)
	}
	if s.Cost != 12 || *s.Tokens != 90 || got.TotalCost != 13 {
		t.Errorf("slice cost %v tokens %v total %v", s.Cost, *s.Tokens, got.TotalCost)
	}
}

func TestBuildEpicCostsUnstampedRetroIsPartial(t *testing.T) {
	impl := tickets.Epic{Name: "loop"}
	oneOffs := tickets.Epic{Name: tickets.OneOffsEpic, Tickets: []tickets.Ticket{
		{Status: "done", Unique: oneoff.RetroKey("gx", "loop"), ElapsedTime: 10},
	}}
	got := buildEpicCosts("gx", impl, []tickets.Epic{impl, oneOffs}, time.Unix(0, 0))
	r := got.Slices[0].Steps[len(got.Slices[0].Steps)-1]
	if r.Cost != nil || *r.Tickets != 1 || !got.Partial {
		t.Errorf("retro = %+v, partial = %v", r, got.Partial)
	}
}
