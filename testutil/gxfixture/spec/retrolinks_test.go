package spec

import (
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
)

func TestRetroLinksTwoSliceScenario(t *testing.T) {
	t.Parallel()
	s := RetroLinksTwoSliceScenario()

	// has fails for each part the epic's frontmatter lacks.
	has := func(name string, parts ...string) {
		for _, part := range parts {
			if !strings.Contains(s.EpicMeta[project+":"+name], part) {
				t.Errorf("%s: frontmatter %q lacks %q", name, s.EpicMeta[project+":"+name], part)
			}
		}
	}
	has("rl-two", "kind: map", SlicesMeta("rl-two-impl", "rl-two-part-2"), "evolved_at:")
	has("rl-two-impl", "merged_at:", "evolved_at:", "evolve_ticket: "+project+":"+tickets.OneOffsEpic+"/01")
	has("rl-two-part-2", "merged_at:", "evolved_at:", "blocked_by: [rl-two-impl]")
	for _, name := range []string{"rl-two", "rl-two-part-2"} {
		if strings.Contains(s.EpicMeta[project+":"+name], "evolve_ticket:") {
			t.Errorf("%s has a done Retro", name)
		}
	}
	if s.DesignSteps[project+":rl-two"] != string(tickets.StepDone) || !s.Hold || len(s.Archived) != 0 {
		t.Errorf("want a finished, held and unarchived Design: step %q, hold %v, archived %d",
			s.DesignSteps[project+":rl-two"], s.Hold, len(s.Archived))
	}

	var retros []string
	for _, e := range s.Epics {
		for _, ticket := range e.Tickets {
			switch {
			case e.Name == tickets.OneOffsEpic:
				retros = append(retros, ticket.Opts.Unique+" "+ticket.Opts.Status)
			case ticket.Opts.Status != "done":
				t.Errorf("%s/%s: status %q, want done", e.Name, ticket.ID, ticket.Opts.Status)
			}
		}
	}
	want := []string{
		oneoff.RetroKey(project, "rl-two-impl") + " done",
		oneoff.RetroKey(project, "rl-two-part-2") + " draft",
	}
	if !slices.Equal(retros, want) {
		t.Errorf("Retros %v, want %v", retros, want)
	}
}
