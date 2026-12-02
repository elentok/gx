package spec

import (
	"slices"
	"testing"

	"github.com/elentok/gx/tickets/ticketmove"
)

func TestBacklogScenario_SeedsThreeBacklogsAndAnUnfinishedMapWithNoTriage(t *testing.T) {
	t.Parallel()
	sc := BacklogScenario()
	open := map[string]int{}
	for _, e := range sc.Epics {
		for _, tk := range e.Tickets {
			if s := tk.Opts.Status; s == "" || s == "open" || s == "draft" {
				open[e.Name]++
			}
		}
	}
	if open["parser"] != 11 || open["sync"] != 5 || open["webui"] != 0 {
		t.Errorf("open tickets = %v, want parser 11, sync 5, webui 0", open)
	}
	backlog, ids, ok := ticketmove.ParseStartDesignNotes(sc.EpicBody[project+":retry-work"])
	if !ok || backlog != "sync" || !slices.Contains(ids, "03") {
		t.Errorf("map Notes = backlog %q ids %v, want sync with a ticket still in the backlog", backlog, ids)
	}
	if len(sc.Triage) != 0 {
		t.Errorf("Triage seeds = %v, want none", sc.Triage)
	}
}
