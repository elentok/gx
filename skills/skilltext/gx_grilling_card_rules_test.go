package skilltext

import "testing"

func TestGrillingHuhRewriteAddsNoClaim(t *testing.T) {
	requirePhrases(t, "gx-grilling Huh? rewrite", collapseSpace(readFile(t, "gx-grilling/SKILL.md")),
		`After a "Huh?"`, "stays unknown", `"Not run" never becomes "should work"`,
		"The rewrite adds no fact", "compare the rewrite with the first card, claim by claim")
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

func TestGxGrillingCardClaimRules(t *testing.T) {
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

func TestGxDesignKnownQuestionsFirst(t *testing.T) {
	requirePhrases(t, "gx-design spec", collapseSpace(readFile(t, "gx-design/spec.md")),
		"list the known questions", "no `## Out of scope` line or closed ticket settles",
		"This round counts toward the 2-round cap", "each scope exclusion the spec would add",
		"each new piece of tooling", "each with a suggested answer")
	requirePhrases(t, "gx-to-spec", collapseSpace(readFile(t, "gx-to-spec/SKILL.md")),
		"## Scope and tooling are design questions", "return each as a question with a suggested answer")
}
