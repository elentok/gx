package skilltext

import (
	"strings"
	"testing"
)

func TestGrillingHuhRewriteAddsNoClaim(t *testing.T) {
	requirePhrases(t, "gx-grilling Huh? rewrite", collapseSpace(readFile(t, "gx-grilling/SKILL.md")),
		`After a "Huh?"`, "stays unknown", `"Not run" never becomes "should work"`,
		"The rewrite adds no fact", "compare the rewrite with the first card, claim by claim")
}

func TestSpecStoryConsistencyRules(t *testing.T) {
	requirePhrases(t, "gx-to-spec", collapseSpace(readFile(t, "gx-to-spec/SKILL.md")),
		"check each answer the Person gave in a `spec-round-` ticket against every drafted story",
		"state the rule as it stands")
	requirePhrases(t, "amend-spec", collapseSpace(readFile(t, "gx-design/amend-spec.md")),
		"against every story", "Add no change-history note")
	requirePhrases(t, "spec.md", collapseSpace(readFile(t, "gx-design/spec.md")),
		"gx-to-spec's answer check and its no-change-history rule")
	requirePhrases(t, "gx-grilling", collapseSpace(readFile(t, "gx-grilling/SKILL.md")),
		"A default that sets a rule is not low-risk: ask it",
		"holds at most 5 lines per round")
}

func TestGrillingPreSendChecklist(t *testing.T) {
	text := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	requirePhrases(t, "gx-grilling pre-send checklist",
		sectionAfter(t, text, "## Pre-send checklist: can the Person answer this card?", "## Sourced facts"),
		`wins over "Keep every fact or caveat" and "Sourced facts" on wording`,
		"1. One decision per card", "2. No undefined term", "3. Start with what will be built",
		"4. Ask about what the Person sees or does", "spec story numbers out of the card body",
		"5. No card depends on another open card", `Never write "see my answer to Q2"`,
		"6. A fact fix that changes nothing to build", "7. Never send the same card twice",
		"8. After a non-recommended answer", `"Closing: ask, or skip and summarize"`,
		"9. The first round of a grill-findings section", "holds no `---` line")
}

func TestGxClaimRules(t *testing.T) {
	ticket := collapseSpace(readFile(t, "gx-design/ticket.md"))
	requirePhrases(t, "gx-design ticket Resolve step",
		sectionAfter(t, ticket, "**Resolve it as its type.**", "**Research.**"),
		"find the nearest existing command or control",
		"copy its refusals and limits", "name it in the reason for the decision")
	requirePhrases(t, "gx-design ticket Record step, before the close",
		sectionAfter(t, ticket, "**Record.**", "gx tickets resolve"),
		"run each command the Resolution names", "as `--help` or one call that writes nothing",
		"add the output to the ticket's claim list", "Never run a call that writes",
		`an "unknown command" answer`, "correct the Resolution when it disagrees with the output",
		"a research ticket that a subagent resolved included")
	requirePhrases(t, "wayfinder chart step 6",
		sectionAfter(t, collapseSpace(readFile(t, "gx-wayfinder/CHART.md")),
			"**Wait, then record.**", "**Close the charting grilling.**"),
		"In a Design, before the close, follow the **Record** step in [ticket.md](../gx-design/ticket.md)",
		"run the commands the Resolution names without writing and add their output to its claim list")
	requirePhrases(t, "gx-grilling claim pre-send check", collapseSpace(readFile(t, "gx-grilling/SKILL.md")),
		"Pre-send check for claims on a card", "reworded or dropped, never sent as written",
		"name the bundle it belongs to", "equals the sum of the listed parts",
		`"earlier decision" or "already decided"`, "With no matching line, cut the citation",
		`A "because" clause`, "A cause that data contradicts is wrong", "against the verb's `--help`")
	requirePhrases(t, "claim-check kinds", collapseSpace(readFile(t, "gx-design/claim-check.md")),
		"a number with its bundle", "equals the sum of the listed parts", `an "earlier decision"`,
		`a "because" clause`, "`gx <verb> --help` says it")
	requirePhrases(t, "wayfinder resolution", collapseSpace(readFile(t, "gx-wayfinder/SKILL.md")),
		"read the research findings file and quote the output line", "same filter and same population")
}

func TestGxDesignQuestionRoundRules(t *testing.T) {
	requirePhrases(t, "gx-design asking", collapseSpace(readFile(t, "gx-design/asking.md")),
		"every one that depends on no other open question",
		"one concrete example of how it happens",
		"or the card says why no such option can exist")
	requirePhrases(t, "gx-design spec", collapseSpace(readFile(t, "gx-design/spec.md")),
		"list the known questions", "no `## Out of scope` line or closed ticket settles",
		"This round counts toward the 2-round cap", "each scope exclusion the spec would add",
		"each with a suggested answer")
	requirePhrases(t, "gx-to-spec", collapseSpace(readFile(t, "gx-to-spec/SKILL.md")),
		"## Scope and tooling are design questions", "return each as a question with a suggested answer",
		"Return all your questions in one reply")

	requirePhrases(t, "wayfinder chart step 4",
		sectionAfter(t, collapseSpace(readFile(t, "gx-wayfinder/CHART.md")),
			"**Create the tickets you can specify now**", "**Fire the research subagents.**"),
		"**In a Design** (a `gx-design` run), when the map gates or holds a feature",
		"file a `research` ticket that lists every place that starts that feature, with file and line",
		"It closes before the spec step")

	spec := designStep(t, "spec.md", "4")
	requirePhrases(t, "spec.md step 4", spec,
		"failure case of an outside tool or service (offline, expired, revoked)",
		"of the operating system and file locks, is unrun until a source shows it",
		"**Spec-ready pass.**", "each state, rename and output shape the stories need",
		"where the error shows, how long it stays, how the Person recovers",
		"what a server restart in the middle does", "the session states against the screens",
		"images, concurrency, click, empty, live and keyboard states",
		"Decide or ask each open item under the [asking rules](asking.md)",
		"joins the known-questions round", "adds no round kind of its own")
	if strings.Index(spec, "**Spec-ready pass.**") > strings.Index(spec, "dispatch a subagent") {
		t.Error("spec.md step 4: the spec-ready pass must come before the spec writer is dispatched")
	}
}
