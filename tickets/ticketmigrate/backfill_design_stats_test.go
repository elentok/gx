package ticketmigrate_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// measured is a full measurement, values the step must strip included.
func measured() ticketmigrate.DesignNumbers {
	return ticketmigrate.DesignNumbers{
		Timed: true,
		Steps: schema.DesignStepStats{
			Spec:       &schema.DesignStepStat{Seconds: new(60), Cost: 2, Tokens: 100},
			ClaimCheck: &schema.DesignStepStat{Cost: 1, Tokens: 10},
		},
		Writers: schema.DesignWriterStats{{Writer: 1, Cost: new(3.0)}},
		Faults: schema.DesignFaults{
			RestartedWriters: new(1), RefusedHandIns: new(1), SpecRedrafts: new(2),
			ReviewFindings: new(3), ScopeFindings: new(1), WrongClaims: new(1),
		},
	}
}

func TestBackfillDesignStats_FillsOnlyMissingAndKeepsValues(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	testutil.WriteFile(t, root, ".archive/past/ticket.md",
		"---\nkind: map\nstatus: done\ndesign_step: done\ndesign_step_stats:\n  spec: {cost: 9, tokens: 9}\ndesign_faults: {spec_redrafts: 7}\n---\n")
	testutil.WriteFile(t, root, "new/ticket.md", "---\nkind: map\nstatus: open\ndesign_step: done\ndesign_gx_version: v1\n---\n")
	testutil.WriteFile(t, root, "early/ticket.md", "---\nkind: map\nstatus: open\ndesign_step: spec\n---\n")

	var names []string
	measure := func(name, dir string) (ticketmigrate.DesignNumbers, error) {
		names = append(names, name)
		return measured(), nil
	}
	changes, err := ticketmigrate.BackfillDesignStats(root, measure, noTotals)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(names, []string{"past"}) || len(changes) != 1 {
		t.Fatalf("measured = %q, changes = %+v, want only the past Design", names, changes)
	}

	check := func() {
		t.Helper()
		got := tickets.LoadEpicTicketMD(filepath.Join(root, ".archive", "past"))
		wantSteps := &schema.DesignStepStats{Spec: &schema.DesignStepStat{Seconds: new(60), Cost: 9, Tokens: 9}}
		if !reflect.DeepEqual(got.DesignStepStats, wantSteps) {
			t.Errorf("steps = %+v", got.DesignStepStats)
		}
		if !reflect.DeepEqual(got.DesignWriterStats, measured().Writers) {
			t.Errorf("writers = %+v", got.DesignWriterStats)
		}
		wantFaults := &schema.DesignFaults{SpecRedrafts: new(7), ReviewFindings: new(3), ScopeFindings: new(1)}
		if !reflect.DeepEqual(got.DesignFaults, wantFaults) {
			t.Errorf("faults = %+v", got.DesignFaults)
		}
		if got.DesignGxVersion != "" {
			t.Errorf("gx version = %q, want none", got.DesignGxVersion)
		}
	}
	check()

	// The transcripts are gone: nothing is measured, and the values stay.
	path := filepath.Join(root, ".archive", "past", "ticket.md")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	gone := func(name, dir string) (ticketmigrate.DesignNumbers, error) { return ticketmigrate.DesignNumbers{}, nil }
	for _, rerun := range []func(string, string) (ticketmigrate.DesignNumbers, error){measure, gone} {
		changes, err = ticketmigrate.BackfillDesignStats(root, rerun, noTotals)
		if err != nil || len(changes) != 0 {
			t.Fatalf("rerun changes = %+v, err = %v, want none", changes, err)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("rerun rewrote the map:\n%s", after)
	}
	check()
}

func TestBackfillDesignStats_NoTimedBounds(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	testutil.WriteFile(t, root, "untimed/ticket.md", "---\nkind: map\nstatus: open\ndesign_step: branch\n---\n")

	untimed := func(name, dir string) (ticketmigrate.DesignNumbers, error) {
		n := measured()
		n.Timed = false
		return n, nil
	}
	if _, err := ticketmigrate.BackfillDesignStats(root, untimed, noTotals); err != nil {
		t.Fatal(err)
	}

	got := tickets.LoadEpicTicketMD(filepath.Join(root, "untimed"))
	if got.DesignStepStats != nil || got.DesignWriterStats != nil {
		t.Errorf("steps = %+v, writers = %+v, want none", got.DesignStepStats, got.DesignWriterStats)
	}
	if got.DesignFaults == nil || got.DesignFaults.ReviewFindings == nil {
		t.Errorf("faults = %+v, want the review findings", got.DesignFaults)
	}

	failed := errors.New("boom")
	_, err := ticketmigrate.BackfillDesignStats(root, func(string, string) (ticketmigrate.DesignNumbers, error) {
		return ticketmigrate.DesignNumbers{}, failed
	}, noTotals)
	if !errors.Is(err, failed) {
		t.Errorf("err = %v, want the measuring error", err)
	}
}

func noTotals([]string) (int64, float64, error) { return 0, 0, ticketmigrate.ErrUnreadable }

func TestBackfillDesignStats_BuildCostPerTicket(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write := func(path, content string) { testutil.WriteFile(t, root, path, content) }
	ticket := func(id, typ, session, extra string) {
		write(".archive/past-impl/issues/"+id+"-t.md", fmt.Sprintf(
			"---\nid: %q\ntype: %s\nstatus: done\nsession_ids: [%s]\n%s---\nBody.\n", id, typ, session, extra))
	}
	const past = "---\nkind: map\nstatus: done\ndesign_step: done\n---\n"
	write(".archive/past/ticket.md", past)
	ticket("01", "implement", "one", "")
	ticket("02", "implement", "four", "")
	ticket("03", "implement", "gone", "")
	ticket("04", "code-review", "review", "")
	ticket("04a", "implement", "fix", "parent: \"04\"\n")
	write("lost/ticket.md", past)
	write("lost-impl/issues/01-t.md", "---\nid: \"01\"\ntype: implement\nstatus: done\nsession_ids: [gone]\n---\nBody.\n")
	write("building/ticket.md", past)
	write("building-impl/issues/01-t.md", "---\nid: \"01\"\ntype: implement\nstatus: done\nsession_ids: [one]\n---\nBody.\n")
	write("building-impl/issues/02-t.md", "---\nid: \"02\"\ntype: implement\nstatus: open\n---\nBody.\n")

	costs := map[string]float64{"one": 1, "four": 4, "review": 100, "fix": 100}
	totals := func(ids []string) (int64, float64, error) {
		cost, ok := costs[ids[0]]
		if !ok {
			return 0, 0, ticketmigrate.ErrUnreadable
		}
		return 1, cost, nil
	}
	nothing := func(string, string) (ticketmigrate.DesignNumbers, error) { return ticketmigrate.DesignNumbers{}, nil }
	cost := func(dir string) *float64 {
		return tickets.LoadEpicTicketMD(filepath.Join(root, dir)).DesignBuildCost
	}

	changes, err := ticketmigrate.BackfillDesignStats(root, nothing, totals)
	if err != nil {
		t.Fatal(err)
	}
	if got := cost(".archive/past"); got == nil || *got != 2.5 || len(changes) != 1 {
		t.Errorf("build cost = %v, changes = %+v, want 2.5 in 1 change", got, changes)
	}
	if got := cost("lost"); got != nil {
		t.Errorf("build cost with no readable session = %v, want none", *got)
	}
	if got := cost("building"); got != nil {
		t.Errorf("build cost of a half-built epic = %v, want none", *got)
	}

	changes, err = ticketmigrate.BackfillDesignStats(root, nothing, noTotals)
	if err != nil || len(changes) != 0 {
		t.Fatalf("rerun changes = %+v, err = %v, want none", changes, err)
	}
	if got := cost(".archive/past"); got == nil || *got != 2.5 {
		t.Errorf("build cost after the rerun = %v, want 2.5", got)
	}
}
