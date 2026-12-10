package ticketmigrate_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

func TestBackfillTicketModels_StampsReadableDoneTicketsOnce(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write := func(id, front string) {
		testutil.WriteFile(t, root, "e/issues/"+id+"-a.md", "---\nid: \""+id+"\"\ntype: implement\n"+front+"---\nBody.\n")
	}
	testutil.WriteFile(t, root, "e/ticket.md", "---\nstatus: open\n---\n")
	write("01", "status: done\ntotal_tokens: 10\nactual_cost: 3\nsession_ids: [ok]\n")
	write("02", "status: done\ntotal_tokens: 10\nactual_cost: 3\nsession_ids: [gone]\n")
	write("03", "status: open\nsession_ids: [ok]\n")
	write("04", "status: done\ntotal_tokens: 10\nactual_cost: 3\nsession_ids: [ok]\nmodel_costs: {old: 3}\n")

	var calls int
	models := func(ids []string) (schema.ModelCosts, error) {
		calls++
		if ids[0] == "gone" {
			return nil, fmt.Errorf("x: %w", ticketmigrate.ErrUnreadable)
		}
		return schema.ModelCosts{"claude-opus-4-8": 2, "claude-haiku-4-5": 1}, nil
	}
	if _, err := ticketmigrate.BackfillTicketModels(root, models); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("models read %d times, want 2 (01 and the unreadable 02)", calls)
	}
	read := func(id string) tickets.Ticket {
		t.Helper()
		st, err := schema.ParseTicket(filepath.Join(root, "e", "issues", id+"-a.md"))
		if err != nil {
			t.Fatal(err)
		}
		return tickets.Ticket{ModelCosts: st.ModelCosts, ActualCost: st.ActualCost}
	}
	if got := read("01"); !reflect.DeepEqual(got.ModelCosts, schema.ModelCosts{"claude-opus-4-8": 2, "claude-haiku-4-5": 1}) || got.ActualCost != 3 {
		t.Errorf("01 = %+v, want the split and the saved cost", got)
	}
	if got := read("02"); got.ModelCosts != nil {
		t.Errorf("unreadable 02 got %v", got.ModelCosts)
	}
	if got := read("04"); !reflect.DeepEqual(got.ModelCosts, schema.ModelCosts{"old": 3}) {
		t.Errorf("04 split replaced: %v", got.ModelCosts)
	}

	calls = 0
	if _, err := ticketmigrate.BackfillTicketModels(root, models); err != nil || calls != 1 {
		t.Errorf("rerun read %d times (err %v), want only the unreadable 02", calls, err)
	}
}

func TestBackfillImplStepModels_AddsModelsKeepsSavedNumbers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	testutil.WriteFile(t, root, "e/ticket.md", "---\nstatus: done\nmerged_at: 2026-01-01T00:00:00Z\n"+
		"impl_step_stats:\n  implementation: {tickets: 1, seconds: 9, cost: 9, tokens: 9}\n---\n")
	testutil.WriteFile(t, root, "e/issues/01-a.md", "---\nid: \"01\"\ntype: implement\nstatus: done\n"+
		"total_tokens: 10\nactual_cost: 3\nmodel_costs: {claude-opus-4-8: 3}\n---\nBody.\n")

	changes, err := ticketmigrate.BackfillImplStepModels(root)
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %+v, err = %v", changes, err)
	}
	got := tickets.LoadEpicTicketMD(filepath.Join(root, "e")).ImplStepStats.Implementation
	want := &schema.ImplStepStat{Tickets: 1, Seconds: 9, Cost: 9, Tokens: 9, Models: schema.ModelCosts{"claude-opus-4-8": 3}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("implementation = %+v, want %+v", got, want)
	}
	if again, err := ticketmigrate.BackfillImplStepModels(root); err != nil || len(again) != 0 {
		t.Errorf("rerun changes = %+v, err = %v", again, err)
	}
}

func TestBackfillDesignModels_AddsMeasuredModelsToSavedSteps(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	testutil.WriteFile(t, root, "m/ticket.md", "---\nkind: map\nstatus: done\ndesign_step: done\n"+
		"design_step_stats:\n  spec: {cost: 9, tokens: 9}\n  ticket_types:\n    research: {cost: 1, tokens: 1}\n---\n")
	measure := func(string, string) (schema.DesignStats, error) {
		return schema.DesignStats{Timed: true, Steps: schema.DesignStepStats{
			Spec:        &schema.DesignStepStat{Cost: 2, Models: schema.ModelCosts{"claude-opus-4-8": 2}},
			Review:      &schema.DesignStepStat{Cost: 5, Models: schema.ModelCosts{"claude-opus-4-8": 5}},
			TicketTypes: map[string]*schema.DesignStepStat{"research": {Cost: 1, Models: schema.ModelCosts{"claude-sonnet-5-5": 1}}},
		}}, nil
	}
	if _, err := ticketmigrate.BackfillDesignModels(root, measure); err != nil {
		t.Fatal(err)
	}
	got := tickets.LoadEpicTicketMD(filepath.Join(root, "m")).DesignStepStats
	want := &schema.DesignStepStats{
		Spec:        &schema.DesignStepStat{Cost: 9, Tokens: 9, Models: schema.ModelCosts{"claude-opus-4-8": 2}},
		TicketTypes: map[string]*schema.DesignStepStat{"research": {Cost: 1, Tokens: 1, Models: schema.ModelCosts{"claude-sonnet-5-5": 1}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("steps = %+v / %+v, want only models added to saved steps", got.Spec, got.TicketTypes["research"])
	}
}
