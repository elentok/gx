package skilltext

import (
	"strings"
	"testing"
)

const askingLink = "(../gx-design/asking.md)"

func TestGxDesignAskingRules(t *testing.T) {
	text := collapseSpace(readFile(t, "gx-design/asking.md"))
	grilling := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))

	t.Run("LinkedFromAskingQuestions", func(t *testing.T) {
		design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
		section := sectionAfter(t, design, "## Asking questions", "### Keeping the mock current")
		requirePhrases(t, "gx-design Asking questions", section, "(asking.md)")
	})

	t.Run("AsksFiveCasesAndDecidesTheRest", func(t *testing.T) {
		requirePhrases(t, "asking.md", text,
			"adds or drops a feature, screen, command or setting",
			"changes or removes how something works today",
			"sets how something looks, or the words users will read",
			"spends money or usage limit, or can delete or rewrite data or published work",
			"needs a fact or file only the Person has",
			"Decide every other choice alone and record it",
			"Checks, gates and ticket flow that a project ships are product behaviour",
			"Test fixtures, proof scripts, test plans and ticket splits are not",
			"map tickets, charting, spec questions, review findings and claim fixes")
	})

	t.Run("AsksScopeFirst", func(t *testing.T) {
		requirePhrases(t, "asking.md", text,
			"scope and new-concept questions come first",
			"A question that depends on one of them waits")
	})

	t.Run("ReplacesGrillingRules", func(t *testing.T) {
		for _, heading := range []string{
			"Low-risk questions: decided unless you object",
			"Pre-send checklist: can the Person answer this card?",
			"Closing: ask, or skip and summarize",
		} {
			requirePhrases(t, "gx-grilling", grilling, "## "+heading)
			requirePhrases(t, "asking.md", text, `"`+heading+`"`)
		}
		requirePhrases(t, "asking.md", text,
			`no "Decided unless you object" list`,
			`no "Accept these defaults?" card`,
			`no "Shared understanding" card`,
			"print the short summary",
			"The Destination is still grilled for scope")
	})

	t.Run("GrillingExceptions", func(t *testing.T) {
		lowRisk := sectionAfter(t, grilling, "## Low-risk questions", "Before asking each question")
		_, afterDoubt, ok := strings.Cut(lowRisk, "When in doubt, ask.")
		if !ok || !strings.Contains(afterDoubt, askingLink) {
			t.Errorf("gx-grilling lacks the design exception at %q", "When in doubt, ask")
		}

		closing := sectionAfter(t, grilling, "## Closing: ask, or skip and summarize", "The unit the rule looks at")
		requirePhrases(t, "gx-grilling closing section", closing, askingLink)
	})

	// The skills that also run alone must scope each of these rules to a Design.
	t.Run("GrillingTicketDecidedAlone", func(t *testing.T) {
		wayfinder := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
		types := sectionAfter(t, wayfinder, "## Ticket Types", "## Fog of war")
		requirePhrases(t, "gx-wayfinder Ticket Types", types,
			"In a Design", "(../gx-design/asking.md)",
			"this overrides the rule that a grilling agent never answers its own questions",
			"with nothing to ask is resolved by the Agent with no card",
			`"Decided by default"`)
		requirePhrases(t, "gx-design ticket.md", collapseSpace(readFile(t, "gx-design/ticket.md")),
			"With nothing to ask, resolve it with no card", "`### Decided by default`")
	})

	t.Run("ChartingPrintsNoClosingCard", func(t *testing.T) {
		chart := collapseSpace(readFile(t, "gx-wayfinder/CHART.md"))
		frontier := sectionAfter(t, chart, "**Map the frontier.**", "**Fill in the map**")
		requirePhrases(t, "CHART Map the frontier", frontier,
			"In a Design", "(../gx-design/asking.md)",
			"ask only what its list names and file tickets for the rest",
			"The Destination is still grilled for scope")
		closing := sectionAfter(t, chart, "**Close the charting grilling.**", "8. Stop")
		requirePhrases(t, "CHART Close the charting grilling", closing,
			"In a Design", "no closing card", "print the short summary",
			"Outside a Design, ask the closing round once")
	})

	t.Run("ManualWorkAgentFirst", func(t *testing.T) {
		wayfinder := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
		grillingBullet := sectionAfter(t, wayfinder, "**Grilling** (HITL)", "## Fog of war")
		requirePhrases(t, "gx-wayfinder Grilling", grillingBullet,
			"In a Design, first run what you can", "one checklist for the rest", `"work done?" card`)
		requirePhrases(t, "gx-design ticket.md", collapseSpace(readFile(t, "gx-design/ticket.md")),
			"First run what you can", "one checklist for the rest", `"work done?" card`)
	})

	t.Run("PrototypeCardsAndBranch", func(t *testing.T) {
		logic := collapseSpace(readFile(t, "gx-prototype/LOGIC.md"))
		requirePhrases(t, "gx-prototype LOGIC.md", logic,
			"In a Design", "(../gx-design/asking.md)",
			"only for a behaviour on its asking list", "with no card")
		prototype := collapseSpace(readFile(t, "gx-prototype/SKILL.md"))
		branch := sectionAfter(t, prototype, "## Pick a branch", "## Rules that apply to both")
		requirePhrases(t, "gx-prototype Pick a branch", branch,
			"In a Design", "pick the branch yourself")
	})

	t.Run("MockLinksCheckedBeforeAsking", func(t *testing.T) {
		prototype := collapseSpace(readFile(t, "gx-prototype/SKILL.md"))
		rule := sectionAfter(t, prototype, "**Link the mock from the question.**", "**Capture it when done.**")
		requirePhrases(t, "gx-prototype mock links", rule,
			"In a Design", "open each mock link and check that it loads before you ask")
		requirePhrases(t, "asking.md", text, "open each mock link and check that it loads")
	})

	t.Run("DomainChallengesOnlyForNewConcepts", func(t *testing.T) {
		modeling := collapseSpace(readFile(t, "gx-domain-modeling/SKILL.md"))
		session := sectionAfter(t, modeling, "## During the session", "### Challenge against the glossary")
		requirePhrases(t, "gx-domain-modeling During the session", session,
			"In a Design", "(../gx-design/asking.md)",
			"term and contradiction challenges only for a new concept")
	})

	t.Run("SpecWriterDecidesFromFirstDraft", func(t *testing.T) {
		spec := designStep(t, "spec.md", "4")
		requirePhrases(t, "gx-design spec step 4", spec,
			"(asking.md#when-to-ask)",
			"A new command or setting is a question; test tooling is not",
			"From the first draft, the subagent decides every other choice")
		writer := sectionAfter(t, collapseSpace(readFile(t, "gx-to-spec/SKILL.md")),
			"## Scope and tooling are design questions", "## Process")
		requirePhrases(t, "gx-to-spec scope and tooling", writer,
			"In a Design", "(../gx-design/asking.md#when-to-ask)",
			"a new command or setting", "Test tooling", "is not a question",
			"`## Self-decided design questions`")
	})

	t.Run("ThirdDraftStillAsksThreeKinds", func(t *testing.T) {
		bullet := sectionAfter(t, designStep(t, "spec.md", "4"), "**From the third draft on**", "**Research or prototype.**")
		requirePhrases(t, "gx-design third draft", bullet,
			"scope and new things", "spending money or usage limit",
			"deleting or rewriting data or published work", `"normally asked"`)
	})

	t.Run("NewE2eFlowsAreTheAgents", func(t *testing.T) {
		flows := sectionAfter(t, collapseSpace(readFile(t, "gx-to-spec/SKILL.md")),
			"## New e2e flows", "## Verification")
		requirePhrases(t, "gx-to-spec New e2e flows", flows,
			"In a Design, you decide this list", "choice list")
		requirePhrases(t, "asking.md", text, "## The choice list", "`choices.md`", "new e2e flow list")
	})

	t.Run("OffListFixesCheckedAtOnce", func(t *testing.T) {
		step6 := designStep(t, "review.md", "6")
		requirePhrases(t, "gx-design step 6", step6,
			"(asking.md#when-to-ask)", "check its box in the same step", `"(default)" tag`,
			"go on without waiting")
		claims := collapseSpace(readFile(t, "gx-design/claims.md"))
		check := sectionAfter(t, claims, "## Claim check", "## Claim cards")
		requirePhrases(t, "gx-design claim fixes", check,
			"(asking.md#when-to-ask)", "check its box in the same step")
		cards := sectionAfter(t, claims, "## Claim cards", "## Scope answers")
		requirePhrases(t, "gx-design Claim cards", cards,
			"Only a fix on the asking list gets a card",
			"print the list as information with the summary")
		requirePhrases(t, "gx-design step 4a", designStep(t, "spec.md", "4a"),
			"A fix on the [asking list](asking.md#when-to-ask) is asked of the person now")
	})

	t.Run("ReviewReadsChoiceList", func(t *testing.T) {
		requirePhrases(t, "rubric", collapseSpace(readFile(t, "gx-design/review-rubric.md")),
			"`<root>/<map-slug>/choices.md`", "was never asked is a finding",
			`"normally asked"`, "A missing file is not a finding")
		for _, step := range []string{"5", "6a"} {
			requirePhrases(t, "gx-design review brief "+step, designStep(t, "review.md", step),
				"`gx tickets root`", "`<map-slug>`")
		}
	})

	t.Run("ChoicesListedAsMade", func(t *testing.T) {
		requirePhrases(t, "asking.md The choice list",
			sectionAfter(t, text, "## The choice list", "## Before asking about a mock"),
			"(final-review.md#choice-list)",
			"The main session adds each choice to `choices.md` in the same step that records it",
			"a Resolution", "`## Self-decided design questions`", `a "(default)" resolution`, "a claim fix",
			"asks it to report its choices in its reply", "the main session adds them")
		const pointer = "(asking.md#the-choice-list)"
		record := sectionAfter(t, collapseSpace(readFile(t, "gx-design/ticket.md")), "**Record.**", "**Map changes.**")
		requirePhrases(t, "gx-design ticket.md Record", record, pointer)
		requirePhrases(t, "gx-design spec step 4", designStep(t, "spec.md", "4"), pointer)
		requirePhrases(t, "gx-design step 6", designStep(t, "review.md", "6"), pointer)
	})

	t.Run("ExportDecisionAsksNobodyOnlyInADesign", func(t *testing.T) {
		requirePhrases(t, "prefactor-tickets.md", collapseSpace(readFile(t, "gx-to-tickets/prefactor-tickets.md")),
			"In a Design, make the export decision yourself",
			"Outside a Design, put the export decision in the ticket, or ask the person while authoring",
			"In either case, never leave it for the implementer")
	})

	// gx-grilling names these two gx-design steps by number as the Destination grillings that always ask.
	t.Run("DestinationStepNumbersMatchGxGrilling", func(t *testing.T) {
		requirePhrases(t, "gx-grilling", grilling,
			`"Chart the map" (gx-design step 1)`,
			"unconfirmed-Destination grilling (gx-design step 2)")
		design := readFile(t, "gx-design/SKILL.md")
		for _, want := range []string{
			"\n1. **The map has no `## Destination`** → report the step as `chart`.",
			"follow gx-wayfinder's \"Chart the map\"",
			"\n2. **`destination_unconfirmed: true`** → follow `gx-grilling` on the Destination alone",
		} {
			if !strings.Contains(design, want) {
				t.Errorf("gx-design/SKILL.md lacks %q", want)
			}
		}
	})
}
