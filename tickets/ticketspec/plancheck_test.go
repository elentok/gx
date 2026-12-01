package ticketspec

import (
	"slices"
	"strings"
	"testing"
)

func checkPlanText(t *testing.T, spec, plan string, states ...MockState) PlanFindings {
	t.Helper()
	p, err := DecodeDraftPlan([]byte(plan))
	if err != nil {
		t.Fatal(err)
	}
	return PlanCheck{Plan: p, Spec: spec, SpecPath: "docs/specs/demo.md", MockStates: states}.Check()
}

func TestPlanCheck_BlockerLoopAndUnknownBlocker(t *testing.T) {
	f := checkPlanText(t, "## User Stories\n\n1. A.\n", `tickets:
  - {slug: a, title: A, window: 30000, blocked_by: [b], stories: [1]}
  - {slug: b, title: B, window: 30000, blocked_by: [a, nothing, "07"]}
`)
	got := strings.Join(f.Misses, "\n")
	for _, want := range []string{"dependency cycle: a -> b -> a", `blocked_by "nothing" is not a ticket`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"07"`) {
		t.Errorf("an existing ticket id is refused:\n%s", got)
	}
}

func TestPlanCheck_LetteredAndGroupedStories(t *testing.T) {
	spec := "## User Stories\n\n1. A.\n1a. B.\n2. C.\n\n## Verification\n\nGroup (stories 1 to 2, including 1a)\n\n- run it\n"
	f := checkPlanText(t, spec, `tickets:
  - {slug: a, title: A, window: 30000, stories: [1, 1a, 2, 9]}
verify:
  stories: [{story: 1, cli_checks: 1}]
`)
	if want := []string{"stories: a: story 9 is not in the spec"}; !slices.Equal(f.Misses, want) {
		t.Errorf("misses = %q, want %q", f.Misses, want)
	}
}

func TestPlanCheck_NoUserVisibleBehaviourNeedsNoVerifyPlan(t *testing.T) {
	spec := "## User Stories\n\n1. A.\n\n## Verification\n\nNo user-visible behaviour.\n"
	f := checkPlanText(t, spec, "tickets:\n  - {slug: a, title: A, window: 30000, stories: [1]}\n")
	if len(f.Misses) != 0 || len(f.Notes) != 1 {
		t.Errorf("misses = %q, notes = %q", f.Misses, f.Notes)
	}
}

// Without a fixture package no ticket can check a mock state, but each state of
// a stored mock still needs its Mock states line.
func TestPlanCheck_MocksWithoutFixtures(t *testing.T) {
	spec := "## User Stories\n\n1. A.\n\n## Verification\n\n1. look\n\n**Mock states**\n\n- `m/01.html`, state `calm`, width 1100\n"
	f := checkPlanText(t, spec, "tickets:\n  - {slug: a, title: A, window: 30000, stories: [1]}\nverify:\n  stories: [{story: 1}]\n",
		MockState{"01.html", "calm"}, MockState{"01.html", "busy"})
	if want := []string{"mocks: 01.html state `busy` has no line in the spec's Mock states list"}; !slices.Equal(f.Misses, want) {
		t.Errorf("misses = %q, want %q", f.Misses, want)
	}
}

func TestMockStatesOf(t *testing.T) {
	html := `<style>[data-mock-state="calm"]{}</style><section data-mock-state="calm"></section><section data-mock-state="busy">`
	want := []MockState{{"01.html", "calm"}, {"01.html", "busy"}}
	if got := MockStatesOf("01.html", html); !slices.Equal(got, want) {
		t.Errorf("states = %v, want %v", got, want)
	}
}
