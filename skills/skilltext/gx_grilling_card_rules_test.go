package skilltext

import "testing"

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

func TestGrillingClaimPreSendCheck(t *testing.T) {
	requirePhrases(t, "gx-grilling claim pre-send check", collapseSpace(readFile(t, "gx-grilling/SKILL.md")),
		"Pre-send check for claims on a card", "reworded or dropped, never sent as written",
		"name the bundle it belongs to", "equals the sum of the listed parts",
		`"earlier decision" or "already decided"`, "With no matching line, cut the citation",
		`A "because" clause`, "A cause that data contradicts is wrong", "against the verb's `--help`",
		"The Person decided only what a card's question asked and they answered",
		`A "Decided by default" line is the Agent's choice`, "the card says the Agent chose it")
	requirePhrases(t, "asking rules", collapseSpace(readFile(t, "gx-design/asking.md")),
		"A detail in a card body that the question did not ask about is the Agent's choice",
		"never as part of the Person's answer")
	requirePhrases(t, "claim checker", collapseSpace(readFile(t, "gx-design/claim-check.md")),
		"cites as the Person's decision a line that is only the Agent's choice is `wrong`")
}

func TestClaimCheckKinds(t *testing.T) {
	requirePhrases(t, "claim-check kinds", collapseSpace(readFile(t, "gx-design/claim-check.md")),
		"a number with its bundle", "equals the sum of the listed parts", `an "earlier decision"`,
		`a "because" clause`, "`gx <verb> --help` says it")
}

func TestWayfinderResolutionClaims(t *testing.T) {
	requirePhrases(t, "wayfinder resolution", collapseSpace(readFile(t, "gx-wayfinder/SKILL.md")),
		"read the research findings file and quote the output line", "same filter and same population")
}
