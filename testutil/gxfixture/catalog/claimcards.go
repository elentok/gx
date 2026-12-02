package catalog

import (
	"slices"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

func init() {
	sc, _ := ClaimCardsScenario(ClaimCardsShapes[0])
	sc.ClaimCardsShaped = true
	Scenarios["claim-cards"] = sc
}

// ClaimCardsShapes are the --shape values of the claim-cards scenario: the
// harness the Design runs on, the default first.
var ClaimCardsShapes = []string{"claude", "codex"}

// ClaimCardsScenario is a Design at its findings round with no review finding,
// so the round holds only the claim cards of its claim list.
func ClaimCardsScenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(ClaimCardsShapes, shape) {
		return spec.Scenario{}, false
	}
	const name = "claim-epic"
	const addr = project + ":" + name
	body := "\n# " + name + "\n\n## Claim list\n\n" +
		"- C1 (verified): " + agentfake.VerifiedClaim + " Proof: " + agentfake.VerifiedClaimProof + "\n" +
		"- [ ] C2 (wrong): " + agentfake.WrongClaim + "\n" +
		"  - Proof: " + agentfake.WrongClaimProof + "\n" +
		"  - Found: " + agentfake.WrongClaimFound + "\n" +
		"  - Fix: " + agentfake.WrongClaimFix + "\n" +
		"- C3 (not verified): " + agentfake.UnverifiedClaim + " Proof: " + agentfake.UnverifiedClaimProof + "\n" +
		"\n## Review findings\n\n- [x] No findings\n"
	pass := "## C1: verified\n\n- Claim: " + agentfake.VerifiedClaim + "\n- Proof: " + agentfake.VerifiedClaimProof +
		" parses the block as one card.\n\n" +
		"## C2: wrong\n\n- Claim: " + agentfake.WrongClaim + "\n- Proof: " + agentfake.WrongClaimFound + "\n"
	sc := spec.Scenario{
		Epics: []epic{{Project: project, Name: name, Tickets: []ticket{
			{ID: "01", Slug: "restart-probe", Opts: servertest.TicketOpts{Type: "research"}},
		}}},
		DesignSteps: map[string]string{addr: string(tickets.StepGrillFindings)},
		EpicMeta:    map[string]string{addr: "status: open\nkind: map\n"},
		EpicBody:    map[string]string{addr: body},
		Files:       map[string]string{"data/gx/tickets/" + project + "/" + name + "/claim-check/pass-1.md": pass},
		Design:      []string{agentfake.DesignTurnClaimCards, agentfake.DesignTurnRunEnd},
		OpenDesigns: []string{addr},
	}
	if shape == "codex" {
		sc.Codex = true
		sc.ProjectExtra = map[string]string{project: `,"agents":{"default-harness":"codex"}`}
	}
	return sc, true
}
