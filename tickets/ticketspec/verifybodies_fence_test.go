package ticketspec

import (
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func TestVerifyBodies_FencesBalanced(t *testing.T) {
	t.Parallel()
	spec := groupedSpec + "\n**Mock states**\n\n- m1\n"
	plan := VerifyPlan{Stories: []PlanStory{story(1, "", 0, "m1"), story(4, "", 0)}}
	entries := []VerifyEntry{
		{Role: RolePart, Slug: "verify-part-1", Type: "verify", Stories: []string{"1", "4"}},
	}
	rechecks := map[string]VerifyRecheck{
		"1": {Finding: "saw ```x``` fail\n```\ninner\n```", FixTicket: "gx:e/9", FixCommit: "abc123"},
	}
	for name, rc := range map[string]map[string]VerifyRecheck{"first run": nil, "recheck": rechecks} {
		ts, err := BuildVerifyTicketBodies(plan, entries, spec, "docs/specs/x.md", 2, rc)
		if err != nil {
			t.Fatal(err)
		}
		for _, vt := range ts {
			if err := schema.ValidateFences(vt.Body); err != nil {
				t.Errorf("%s: %s: %v\n%s", name, vt.Slug, err, vt.Body)
			}
		}
	}

	// One story alone over the part limit, so the packer sets the note.
	big := VerifyPlan{Stories: []PlanStory{story(1, "", 3)}}
	ts, err := BuildVerifyTicketBodies(big, PackVerifyParts(big), spec, "docs/specs/x.md", 2, nil)
	if err != nil {
		t.Fatal(err)
	}
	noted := false
	for _, vt := range ts {
		noted = noted || strings.Contains(vt.Body, "\nNote: over budget:")
		if err := schema.ValidateFences(vt.Body); err != nil {
			t.Errorf("over budget: %s: %v\n%s", vt.Slug, err, vt.Body)
		}
	}
	if !noted {
		t.Errorf("no body holds the over-budget note: %+v", ts)
	}
}
