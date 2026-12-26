package designtext

import (
	"strings"
	"testing"
)

// A fresh session that resolves one map ticket loads only what that ticket needs.
func TestGxDesignResolveStartupReads(t *testing.T) {
	design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	requirePhrases(t, "gx-design step 3",
		sectionAfter(t, design, "3. **Open tickets, or a non-empty", "4. **No `docs/specs/<epic>.md`**"),
		"read [ticket.md](ticket.md)", "gx starts each Continue run on the address of a ticket it just claimed")
	ticket := collapseSpace(readFile(t, "gx-design/ticket.md"))
	requirePhrases(t, "gx-design ticket.md", ticket,
		"a `claimed` ticket named by the address is this run's claim",
		"**Reads for one ticket.**", "`gx tickets show <project:epic> --section Resolution --tickets <ids>`",
		"read [gx-wayfinder](../gx-wayfinder/SKILL.md) only when step 5 below says so",
		"claim the other research tickets on the frontier and run them in parallel",
		"without the `--fits` check: the run ends after this ticket",
		"write one scratchpad file with a `## Resolution` and a `## Decisions` section",
		"`## Out of scope` instead when the answer rules the ticket out of scope",
		"`gx tickets resolve <project:epic/NN> <file>`",
		"skip detection and the `--design-step` call")
	requirePhrases(t, "gx-design Asking questions", sectionAfter(t, design, "## Asking questions", "Never run `gx tickets ask`"),
		"when a question turns on what a domain term means")

	wayfinder := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
	requirePhrases(t, "wayfinder Chart pointer", sectionAfter(t, wayfinder, "### Chart the map", "### Work through the map"),
		"[CHART.md](CHART.md)")
	if strings.Contains(wayfinder, "Always follow both") {
		t.Error("gx-wayfinder/SKILL.md still loads gx-domain-modeling for every grilling ticket")
	}
}
