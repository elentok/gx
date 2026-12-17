package initiativespec_test

import (
	"testing"

	initiativespec "github.com/elentok/gx/testutil/gxfixture/spec/initiative"
	"github.com/elentok/gx/tickets/initiative"
)

func TestSections_BodyParsesBack(t *testing.T) {
	body := initiativespec.Sections{
		Prompt:      "Ship it.",
		Milestones:  []initiative.Milestone{{Slug: "first", Name: "First", Goal: "Start"}},
		Assumptions: []initiative.Assumption{initiative.NewAssumption(1, "It works", "first")},
		Deferred:    []initiative.DeferredItem{{Item: "Later", To: "second", Why: "scope", From: "first", State: "open"}},
		Gate: []initiative.GateLine{
			{Kind: initiative.GateHeading, Slug: "first"},
			{Kind: initiative.GateOutcome, Outcome: initiative.OutcomeContinue},
			{Kind: initiative.GateTaught, Text: "it works"},
		},
	}.Body("demo")

	parsed := initiative.ParseBody(body)
	if len(parsed.Milestones) != 1 || len(parsed.Assumptions) != 1 || len(parsed.Deferred) != 1 {
		t.Errorf("counts = %d/%d/%d, want 1/1/1", len(parsed.Milestones), len(parsed.Assumptions), len(parsed.Deferred))
	}
	if len(parsed.GateNotes) != 3 {
		t.Errorf("gate lines = %d, want 3", len(parsed.GateNotes))
	}
}

func TestInitiativeScenario_HoldsTheEpic(t *testing.T) {
	sc := initiativespec.InitiativeScenario("demo", initiativespec.Sections{Prompt: "x"})
	if len(sc.Epics) != 1 {
		t.Errorf("epics = %d, want 1", len(sc.Epics))
	}
}
