package designtext

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestStartDesignHoldsActionableFormOnce(t *testing.T) {
	startDesign := collapseSpace(readFile(t, "gx-start-design/SKILL.md"))
	if n := strings.Count(startDesign, `gx agent actionable "<reason>"`); n != 1 {
		t.Errorf("gx-start-design has the actionable form %d times, want once", n)
	}
}

func TestToTicketsNoSpecModeAnchors(t *testing.T) {
	toTickets := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	start := strings.Index(toTickets, "#### No spec mode")
	end := strings.Index(toTickets, "### 2. Explore")
	if start < 0 || end < start {
		t.Fatal("gx-to-tickets lacks the No spec mode section")
	}
	for _, want := range []string{
		"skip `verify-plan`, `ensure-verify` and the quiz", "`expected_context_window`",
		"`verify-plan --table`", "not implement estimates",
	} {
		if !strings.Contains(toTickets[start:end], normalizeSpace(want)) {
			t.Errorf("No spec mode lacks %q", want)
		}
	}
}

func TestSkillsAskForTierNotModel(t *testing.T) {
	for _, path := range []string{
		"gx-design/SKILL.md", "gx-wayfinder/SKILL.md", "gx-code-review/SKILL.md",
		"gx-evolve/SKILL.md",
	} {
		if !strings.Contains(readFile(t, path), "gx agent model") {
			t.Errorf("%s lacks `gx agent model`", path)
		}
	}
	for _, f := range []string{"gx-research/SKILL.md", "gx-wayfinder/SKILL.md"} {
		if !strings.Contains(readFile(t, f), "`gx agent model worker`") {
			t.Errorf("%s lacks the worker-tier model for research", f)
		}
	}
	hardCoded := regexp.MustCompile(`model: ?"|"(sonnet|opus|haiku)"`)
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if m := hardCoded.Find(data); m != nil {
			t.Errorf("%s hard-codes a model: %q", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// `gx tickets root` already ends in the project folder, and agents read `<map>`
// as project plus epic, so a joined path must use `<map-slug>`.
func TestTicketsRootPathsUseBareMapSlug(t *testing.T) {
	doubled := regexp.MustCompile(`(<root>|\$\(gx tickets root\))/<map>`)
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		if m := doubled.FindString(readFile(t, path)); m != "" {
			t.Errorf("%s holds %q, want <map-slug>", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSkillConventionModelTierAndReasoningEffort(t *testing.T) {
	tracker := collapseSpace(readFile(t, "gx-local-tracker.md"))
	for _, want := range []string{
		"`gx agent model <tier>`",
		"`light`, `worker`, `strongest`",
		"leave out the `model` field",
		"the subagent runs on the session model",
		"first word", "second", "`reasoning_effort`",
	} {
		if !strings.Contains(tracker, want) {
			t.Errorf("gx-local-tracker.md lacks %q", want)
		}
	}
	for _, path := range bundleMarkdownFiles(t) {
		text := readFile(t, path)
		if !strings.Contains(text, "gx agent model") {
			continue
		}
		if !strings.Contains(text, "reasoning_effort") && !strings.Contains(text, "gx-local-tracker.md#skill-conventions") {
			t.Errorf("%s reads `gx agent model` but never says how to pass the effort", path)
		}
	}
}

func TestSkillConventionSubagentWaitRule(t *testing.T) {
	var bundle strings.Builder
	for _, path := range bundleMarkdownFiles(t) {
		bundle.WriteString(collapseSpace(readFile(t, path)))
		bundle.WriteString(" ")
	}
	tracker := collapseSpace(readFile(t, "gx-local-tracker.md"))
	for _, want := range []string{
		"A start call may return before the subagent finishes",
		"Do not run `sleep`, schedule a wake-up or read a subagent's output file.",
	} {
		if !strings.Contains(tracker, want) || strings.Count(bundle.String(), want) != 1 {
			t.Errorf("gx-local-tracker.md must hold %q, once in the bundle", want)
		}
	}
	review := readFile(t, "gx-code-review/SKILL.md")
	launch := collapseSpace(section(t, review, "### Launch", "### Report files"))
	requirePhrases(t, "gx-code-review Launch", launch,
		"`gx agent model worker`",
		"wait as [Skill conventions](../gx-local-tracker.md#skill-conventions) says")
	evolve := collapseSpace(section(t, readFile(t, "gx-evolve/SKILL.md"), "## 3. Deep-read", "### Verify parts"))
	for name, text := range map[string]string{"gx-code-review Launch": launch, "gx-evolve step 3": evolve} {
		if strings.Contains(text, "foreground") {
			t.Errorf("%s still asks for foreground subagents", name)
		}
	}
	requireWaitBansScheduleWakeup(t)
}

func TestGxDesignPhrases(t *testing.T) {
	// A question in a card note waits for the reply.
	checkAnchors(t, "gx-design/spec.md", "A question in a note waits for the reply",
		"answer it in this same session", "never with a `Next:` line", "This holds in the last round too")
	text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	for _, want := range []string{
		// Ends the run after the chart and the Destination.
		"After charting, end the run with the run-end line",
		"end the run with the run-end line: never chain into step 3",
		"Steps 1, 2 and 3 (charting, Destination confirmation and a map ticket) end the run",
		// Questions go through grilling rounds, and `recommended` is an option id.
		"Never run `gx tickets ask` in this session",
		"`recommended` must be the option's `id` exactly as written",
	} {
		if !strings.Contains(text, collapseSpace(want)) {
			t.Errorf("gx-design/SKILL.md lacks %q", want)
		}
	}
}

func TestGxDesignChartAndRubric(t *testing.T) {
	t.Run("ReadsInitialPromptImages", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
		start := strings.Index(text, "The map has no `## Destination`")
		if start < 0 {
			t.Fatal("gx-design/SKILL.md lacks the chart step")
		}
		step := text[start:]
		if end := strings.Index(step, "2. **"); end >= 0 {
			step = step[:end]
		}
		for _, want := range []string{"`Images:`", "`## Initial prompt`"} {
			if !strings.Contains(step, want) {
				t.Errorf("chart step lacks %q", want)
			}
		}
	})

	t.Run("SubagentTiers", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
		start := strings.Index(text, "1. **The map has no `## Destination`**")
		end := strings.Index(text, "2. **`destination_unconfirmed: true`**")
		if start < 0 || end < start {
			t.Fatal("gx-design/SKILL.md lacks the chart step")
		}
		step := text[start:end]
		for _, want := range []string{
			"`gx agent model strongest`",
			"`gx agent model worker`",
			"gx-to-spec, gx-to-tickets and gx-research",
			"Research tickets spawned while charting also use `gx agent model worker`",
		} {
			if !strings.Contains(step, want) {
				t.Errorf("gx-design chart step lacks %q", want)
			}
		}
	})

	t.Run("RubricFlagsSchemaChangeWithoutMigrationStep", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-design/review-rubric.md"))
		if !strings.Contains(text, "without a new migration step") {
			t.Error("rubric lacks the migration step line")
		}
	})
}

func TestGxDesignChainingRules(t *testing.T) {
	text := readFile(t, "gx-design/SKILL.md")
	for _, want := range []string{
		"gx agent context-window --fits",
		"exit 0",
		"gx agent step",
		"before printing the run-end line",
		"`--allow-backward` only for a review finding that becomes a map ticket",
		"Skip claimed tickets",
		"a run never chains into a second map ticket",
		"is a map ticket, end the run: gx claims the ticket",
		"After the last map ticket",
		"the next run starts the spec step (step 4)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("gx-design/SKILL.md lacks %q", want)
		}
	}
	all := designAll(t)
	for _, banned := range []string{"50K", "Never chain out of steps 1", "exactly **one** ticket"} {
		if strings.Contains(all, banned) {
			t.Errorf("gx-design/SKILL.md still has %q", banned)
		}
	}
}

func TestGxDesignSpecStepGrillsInPlace(t *testing.T) {
	text := collapseSpace(readFile(t, "gx-design/spec.md"))
	for _, want := range []string{
		"grill the person in this same session",
		"One round = one closed ticket",
		"`spec-round-`",
		"2-round cap",
		"A detour never resets it",
		"Before each redraft**, run `gx agent context-window --fits spec-redraft`",
		"From the third draft on",
		"## Self-decided design questions",
		"then stop without a redraft",
		"Set `--design-step spec` only after the draft is written",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("gx-design/spec.md lacks %q", want)
		}
	}
	checkAnchors(t, "gx-design/SKILL.md", "The last output line of the check is the verdict word, `fits`")
	if !strings.Contains(readFile(t, "gx-design/review-rubric.md"), "disagree with, or one that changes user\n  stories or scope") {
		t.Error("gx-design/review-rubric.md lacks the self-decided questions line")
	}
	for _, banned := range []string{"and stop, without chaining", "file them as `grilling` map tickets"} {
		for _, path := range []string{"gx-design/SKILL.md", "gx-design/spec.md"} {
			if strings.Contains(collapseSpace(readFile(t, path)), banned) {
				t.Errorf("%s still has %q", path, banned)
			}
		}
	}
}

func TestGxDesignProbeTicketType(t *testing.T) {
	design := collapseSpace(readFile(t, "gx-design/spec.md"))
	step := sectionAfter(t, design, "**Research or prototype.**", "A spec never carries open design questions")
	requirePhrases(t, "gx-design step 4", step,
		"needs research or a prototype becomes an open probe map ticket",
		"never a `grilling` one",
		"`research` or `prototype`",
		"[Ticket Types](../gx-wayfinder/SKILL.md#ticket-types)",
		"`wayfinder:<type>` label",
	)

	wayfinder := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
	types := sectionAfter(t, wayfinder, "## Ticket Types", "## Fog of war")
	requirePhrases(t, "gx-wayfinder Research", sectionAfter(t, types, "- **Research**", "- **Prototype**"),
		"unattended probes and measurements")
	requirePhrases(t, "gx-wayfinder Ticket Types", types,
		"real-run probe is `research` when the agent can answer it alone",
		"`prototype` when the person must react to an artifact")
}

// gx refuses `--type task`, so no skill may teach it as a map ticket type.
func TestGxWayfinderTicketTypes(t *testing.T) {
	wayfinder := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
	labels := sectionAfter(t, wayfinder, "label, one of", "(see [Ticket Types]")
	if want := "label, one of `research`, `prototype`, `grilling` "; labels != want {
		t.Errorf("gx-wayfinder label list = %q, want %q", labels, want)
	}

	types := sectionAfter(t, wayfinder, "## Ticket Types", "## Fog of war")
	if strings.Contains(types, "**Task**") {
		t.Error("gx-wayfinder Ticket Types still has a **Task** bullet")
	}
	requirePhrases(t, "gx-wayfinder Research", sectionAfter(t, types, "- **Research**", "- **Prototype**"),
		"manual work the agent can do alone")
	requirePhrases(t, "gx-wayfinder Grilling", sectionAfter(t, types, "- **Grilling**", "- **Task**"),
		"manual work the person must do", "checklist", "the person says the work is done")

	maps := collapseSpace(readFile(t, "gx-tracker-maps.md"))
	requirePhrases(t, "gx-tracker-maps Child ticket", sectionAfter(t, maps, "- **Child ticket**", "- **Blocking**"),
		"`research`, `prototype` or `grilling`")
}

func TestGxDesignSecondReview(t *testing.T) {
	text := readFile(t, "gx-design/SKILL.md")
	checkAnchors(t, "gx-design/review.md",
		"go back to \"Detecting the next step\"",
		"`(stories/scope changed)`",
		"--design-step review --allow-backward",
		"the first checklist with its resolutions and the full spec",
		"only the changed stories and scope and what they affect",
		"`- [x] No findings`",
		"Never run a third review")
	checkAnchors(t, "gx-design/SKILL.md", "`## Re-review findings`", "neither findings section has an unchecked finding")
	review := readFile(t, "gx-design/review.md")
	prev := -1
	for _, marker := range []string{"## Step 6:", "## Step 6a:", "## Step 6b:", "## Step 6c:"} {
		i := strings.Index(review, marker)
		if i <= prev {
			t.Errorf("gx-design/review.md: %q missing or out of order", marker)
		}
		prev = i
	}
	order := []string{"\n6. **", "\n6a. **", "\n6b. **", "\n7. **"}
	last := -1
	for _, marker := range order {
		i := strings.Index(text, marker)
		if i <= last {
			t.Errorf("gx-design/SKILL.md: %q missing or out of order", marker)
		}
		last = i
	}
	if strings.Contains(review, "continue to step 7 in the same run.") {
		t.Error("step 6 still continues straight to step 7")
	}
	if n := strings.Count(text, "--allow-backward` only for"); n != 1 {
		t.Errorf("--allow-backward rule appears %d times, want 1", n)
	}
	if !strings.Contains(text, "and for the move back to `review` for the second review") {
		t.Error("--allow-backward rule lacks the second case")
	}
}

func TestGxDesignMapTicketAfterSpec(t *testing.T) {
	design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	requirePhrases(t, "--design-step rules",
		sectionAfter(t, design, "- A move to an earlier step", "## Prefer the correct fix"),
		"for a map ticket opened after the spec exists (step 3)",
		"for the run-end `--design-step resolve-tickets` call when the next step is a map ticket and the spec file exists")
	requirePhrases(t, "gx-design ticket.md", collapseSpace(readFile(t, "gx-design/ticket.md")),
		"`docs/specs/<epic>.md` exists", "`--allow-backward`",
		"amend the spec with the answer before the run moves on",
		"the run-end `--design-step resolve-tickets` call needs `--allow-backward`",
		"report any error from it in the run-end output")
	requirePhrases(t, "After every run", design[strings.Index(design, "## After every run"):],
		"the next run starts at step 4 and no draft exists", "leave `design_step` where it is",
		"for a next map ticket with a spec on disk, add `--allow-backward`",
		"with no spec, skip the call",
		"report any error from this call in the run-end output")
}

func TestGxDesignFindingAmendments(t *testing.T) {
	design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	pointer := "[amend-spec.md](amend-spec.md)"
	requirePhrases(t, "gx-design ticket.md", collapseSpace(readFile(t, "gx-design/ticket.md")), pointer)

	step6 := designStep(t, "review.md", "6")
	requirePhrases(t, "gx-design step 6", step6, pointer,
		"`<root>/<map-slug>/mocks/`",
		"wording included",
		"adds a screen element to a mocked screen that the mock lacks",
		"Do not edit the stored mock",
		"`--type prototype`", "`wayfinder:prototype`",
		"one ticket per affected mock file, after all findings of the batch are grilled and recorded",
		"names the findings, the stored mock path, and the states and elements that change",
		"keeps every approved state of the old file, changed or not",
		"a resolution that names the filed ticket",
		"`--design-step resolve-tickets --allow-backward`",
		"end the run with the run-end line",
		"Never resolve that ticket in the run that filed it")

	requirePhrases(t, "gx-design step 6b", designStep(t, "review.md", "6b"), pointer,
		"filed a `prototype` ticket, end the run", "resolves before step 7")

	requirePhrases(t, "--design-step rules",
		sectionAfter(t, design, "- A move to an earlier step", "## Prefer the correct fix"),
		"(steps 5, 6 and 6b)")

	requirePhrases(t, "gx-design Amending the spec",
		collapseSpace(readFile(t, "gx-design/amend-spec.md")),
		"before the finding is checked off",
		"before the run moves on",
		"`## Verification` entry for each changed or added rule or story",
		"A new story gets a new entry",
		"(../gx-to-spec/SKILL.md)", "Mock states list",
		"other lines that state the old rule",
		"`Source:` line", "every map ticket the spec now rests on",
		"new mock path, state names and part names",
		"Search by the rule's own terms", "every copy holds the same members",
		"the other specs, the skills and the project's agent docs",
		"Implementation Decisions", "read that ticket's question section against the amended rule")
	requirePhrases(t, "gx-design step 6 search terms", step6, "names the search terms used")
}

func TestGxDesignSpecRoundSlugScope(t *testing.T) {
	design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	requirePhrases(t, "gx-design step 3",
		sectionAfter(t, design, "3. **Open tickets, or a non-empty", "4. **No `docs/specs/<epic>.md`**"),
		"When no map ticket is open and `## Not yet specified` is non-empty",
		"before you ask the person anything",
		"one ticket per decision with `gx tickets add`",
		"[Ticket Types](../gx-wayfinder/SKILL.md#ticket-types)", "`wayfinder:<type>` label",
		"does not start with `spec-round-`",
		"Remove each graduated patch",
		"Decisions so far already answers, with no ticket",
		"resolve the tickets as normal frontier tickets")
	requirePhrases(t, "gx-design spec round",
		sectionAfter(t, designStep(t, "spec.md", "4"), "**One round = one closed ticket.**", "**2-round cap.**"),
		"`spec-round-` prefix is only for a round on design questions the spec writer returned",
		"never uses it")
}

func TestGxGrillingLowRiskDefaults(t *testing.T) {
	text := readFile(t, "gx-grilling/SKILL.md")
	for _, want := range []string{
		"decided unless you object",
		"changes no user story, no scope and not the Destination",
		"cheap to reverse",
		"When in doubt, ask",
		"**Decided unless you object**",
		"Accept these defaults?",
		"An objected default is asked like any other question",
		"Decided by default",
		"(default)",
	} {
		if !strings.Contains(strings.ToLower(text), strings.ToLower(want)) {
			t.Errorf("gx-grilling/SKILL.md lacks %q", want)
		}
	}
	if !strings.Contains(designStep(t, "review.md", "6"), `"(default)"`) {
		t.Error("gx-design/review.md step 6 lacks the (default) rule")
	}
}

func TestGxGrillingMissingCaseChecklist(t *testing.T) {
	text := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	requirePhrases(t, "gx-grilling missing-case checklist",
		sectionAfter(t, text, "## Missing-case checklist", "## Pre-send checklist"),
		"size caps", "every status", "Gone resources", "go stale", "merge base", "room",
		"state changes", "Initiative", "delivery mode")
}

func TestGxGrillingConstraintsFirst(t *testing.T) {
	text := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	requirePhrases(t, "gx-grilling constraints rule", sectionAfter(t, text, "## Constraints before places", "## Low-risk questions"),
		"one card that asks which constraints apply", "a gx file in the repo", "a per-user switch",
		"editable in the web UI", "wait for that answer", "`Decisions so far`", "no separate switch")
	requirePhrases(t, "gx-grilling never-defaulted kinds", sectionAfter(t, text, "## Low-risk questions", "## Pre-send checklist"),
		"a default value", "a note or message text the Person will see",
		"which setting wins when two apply", "where a setting lives")
	requirePhrases(t, "gx-grilling pre-send checklist", sectionAfter(t, text, "## Pre-send checklist", "## Sourced facts"),
		"places or owners of a setting", "constraints are known or asked")
}

// grillingSkipRuleGaps returns the phrases of the skip-the-question rule that
// text lacks.
func grillingSkipRuleGaps(text string) []string {
	var gaps []string
	for _, want := range []string{
		"skip the question",
		"3 or more rounds",
		"is not counted",
		"non-recommended answer changed a user story, the scope or the map's Destination",
		"raised a new question, which then needed a later round",
		"a clarifying note, an objected low-risk default, and a second round that only confirms the first",
		"When you cannot tell, ask",
		`"Chart the map" (gx-design step 1)`,
		"unconfirmed-Destination grilling (gx-design step 2)",
		"A map ticket",
		"A `spec-round-` ticket",
		"`## Review findings` or `## Re-review findings`",
		"`(stories/scope changed)` marker",
		"print the summary once, as the last text before the next round or the run-end line",
		"no `❓ **Q` marker and no `gx-question` block",
		"`✅ ... Next:` line",
		"defines no reply to it",
		"`## Decisions so far`",
		"Do not reopen the grilling",
		"only asks earlier questions again",
		"only asks permission to spend money or to go ahead with a step",
	} {
		if !strings.Contains(text, want) {
			gaps = append(gaps, want)
		}
	}
	return gaps
}

func TestGxGrillingSkipsSharedUnderstandingAfterStraightforwardGrilling(t *testing.T) {
	text := readFile(t, "gx-grilling/SKILL.md")
	for _, gap := range grillingSkipRuleGaps(text) {
		t.Errorf("gx-grilling/SKILL.md lacks %q", gap)
	}
	if strings.Contains(text, "Do not act on it until the user confirms") {
		t.Error("gx-grilling/SKILL.md still gates on the user confirming a shared understanding")
	}
}

func TestGxGrillingSkipRule_FailsWithoutDestinationException(t *testing.T) {
	text := readFile(t, "gx-grilling/SKILL.md")
	broken := strings.ReplaceAll(text, "unconfirmed-Destination grilling (gx-design step 2)", "")
	if len(grillingSkipRuleGaps(broken)) == 0 {
		t.Error("skip rule check passes without the Destination exception")
	}
}

func TestGxGrillingOptionsBlockRules(t *testing.T) {
	text := normalizeSpace(readFile(t, "gx-grilling/SKILL.md"))
	if strings.Contains(text, "list every alternative") {
		t.Error("gx-grilling/SKILL.md still tells the agent to list every alternative")
	}
	for _, want := range []string{
		"An `options` or `multi-select` block takes 2 to 6 options",
		"Word a `yes-no` question so that \"Yes\" is your recommended answer",
		"Never mix lettered options into a `yes-no` question",
		"the `➡️` line must start with the same word as `recommended`",
		"do not use `yes-no`: use `type: options` with two labelled options",
		"must all say the same thing",
	} {
		if !strings.Contains(text, normalizeSpace(want)) {
			t.Errorf("gx-grilling/SKILL.md lacks %q", want)
		}
	}
}

func TestDesignSettlesConfirmationsBeforeSpec(t *testing.T) {
	checkAnchors(t, "gx-design/review-rubric.md", "Does the spec say the implementer confirms, checks or verifies something?")
	checkAnchors(t, "gx-design/spec.md", "a design question, never an implementer's choice")
	rawWayfinder := readFile(t, "gx-wayfinder/SKILL.md")
	if !strings.Contains(rawWayfinder, "unless the calling skill allows more") {
		t.Error("gx-wayfinder/SKILL.md lacks the calling-skill exception")
	}
	if strings.Contains(rawWayfinder, "never resolve more than one ticket per session**, with the exception") {
		t.Error("gx-wayfinder/SKILL.md still has the old one-ticket rule")
	}
	wayfinder := normalizeSpace(rawWayfinder)
	want := "[Sourced facts](../gx-grilling/SKILL.md#sourced-facts)"
	if !strings.Contains(wayfinder, want) {
		t.Errorf("gx-wayfinder/SKILL.md lacks %q", want)
	}
}

func TestGroundedGrillingFacts(t *testing.T) {
	grilling := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	requirePhrases(t, "gx-grilling Sourced facts", sectionAfter(t, grilling, "## Sourced facts", "## Closing"),
		"performance", "OS behaviour", "source", "code, a captured screen or a probe", "how often the case happens",
		"default", "probe ticket", "ask the rest of the round now", "no map", "Find the fact with a sub-agent",
		"[gx-design](../gx-design/SKILL.md) step 4", "after the rest of its batch is grilled and recorded")

	const pointer = "[Sourced facts](../gx-grilling/SKILL.md#sourced-facts)"
	wayfinder := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
	requirePhrases(t, "gx-wayfinder 3a", sectionAfter(t, wayfinder, "3a. ", "4. Record the resolution"), pointer)

	step := designStep(t, "spec.md", "4")
	requirePhrases(t, "gx-design step 4", step, pointer)
	list := strings.Index(step, "list the unrun behaviours")
	if dispatch := strings.Index(step, "dispatch a subagent"); list < 0 || list > dispatch {
		t.Error("gx-design step 4 must list the unrun behaviours before the spec writer starts")
	}
}

func TestGxGrillingCardRules(t *testing.T) {
	grilling := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	requirePhrases(t, "gx-grilling card rules",
		sectionAfter(t, grilling, "Make every question **self-contained**", "## Sourced facts"),
		"redesigns a flow across tickets", "how the flow works today and what the redesign changes",
		"short numbered steps", "at the top of the first card's body, before that card's question",
		"no `---` line", "one decision per card",
		"its own recommendation and `gx-question` block")
	requirePhrases(t, "gx-grilling failure case rule",
		sectionAfter(t, grilling, "## Sourced facts", "## Closing"),
		"A card about a failure case says how that case happens", "what leads to it")
	requirePhrases(t, "gx-grilling close rule",
		sectionAfter(t, grilling, "## Closing", "To ask, send"),
		"A round that also asks any new design question counts")
}

func TestPlainWordQuestionCards(t *testing.T) {
	grilling := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	requirePhrases(t, "gx-grilling card rule",
		sectionAfter(t, grilling, "Make every question **self-contained**", "## Sourced facts"),
		"each product term in plain words", "what an earlier decision means for the person",
		"what each answer changes on screen", "what it changes for the person", "even when the card grows",
		"the card says why that thing exists", "finds out first", "Never guess it",
		"the card says who does each such step, the Person or the Agent")

	step := designStep(t, "spec.md", "4")
	requirePhrases(t, "gx-design step 4", step,
		"returned questions are raw input", "[self-contained card rule](../gx-grilling/SKILL.md)", "before you print it")
}

func TestGxGrillingShowsExactCommand(t *testing.T) {
	grilling := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	requirePhrases(t, "gx-grilling card rule",
		sectionAfter(t, grilling, "Make every question **self-contained**", "## Sourced facts"),
		"runs a program or sends a request", "the exact command (with its arguments) or the exact request",
		"do not replace it", "in the question body, as inline code, or as a fenced block when it is long",
		"An option label alone is not enough", "name the option it belongs to",
		"A \"Decided unless you object\" line that runs a program or sends a request shows it too",
		"[Sourced facts](#sourced-facts)", "Never print a guessed one", "with a named placeholder")
}

func TestPrototypeHandOverAsksPickAsGrillingRound(t *testing.T) {
	for _, path := range []string{"gx-prototype/UI.md", "gx-prototype/LOGIC.md"} {
		text := collapseSpace(readFile(t, path))
		if !strings.Contains(text, "`gx-grilling` round") && !strings.Contains(text, "gx-grilling` round") {
			t.Errorf("%s hand-over must ask as a gx-grilling round", path)
		}
		if !strings.Contains(text, "`gx-question` block") {
			t.Errorf("%s hand-over must name the gx-question block", path)
		}
	}
	design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	if !strings.Contains(design, "a prototype ticket is one") {
		t.Error("gx-design Asking questions must name the prototype ticket as HITL")
	}
}

func TestQuestionBlocksAreFlatYAML(t *testing.T) {
	t.Run("GxDesignIsYAML", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
		for _, want := range []string{
			"[gx-tracker-questions.md](../gx-tracker-questions.md)",
			"[gx-tracker-maps.md](../gx-tracker-maps.md)",
			"never JSON",
			"`type`",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("gx-design/SKILL.md lacks %q", want)
			}
		}
	})

	t.Run("LocalTrackerYesNoIsFlat", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-tracker-questions.md"))
		for _, want := range []string{
			"Each is a flat string. A nested map",
			"is not accepted",
			"`recommended: no` is refused",
			"type: yes-no recommended: yes yes: \"The Agent renames the helper.\" no: \"The Agent leaves it as it is.\"",
		} {
			if !strings.Contains(text, want) {
				t.Errorf("gx-tracker-questions.md lacks %q", want)
			}
		}
	})
}

func TestGxDesignLaterPointerAppendsToOutOfScope(t *testing.T) {
	text := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	want := "gx tickets section --append <project:epic> \"Out of scope\" -"
	if !strings.Contains(text, want) {
		t.Errorf("gx-design/SKILL.md lacks %q", want)
	}
	if strings.Contains(text, "gx tickets section <project:epic> \"Out of scope\" -") {
		t.Error("gx-design must never overwrite ## Out of scope with one line")
	}
}

func TestSkillsNameSectionAppendAndGather(t *testing.T) {
	const (
		appendDecision = `gx tickets section --append <project:epic> "Decisions so far" -`
		appendFile     = "`gx tickets section --append <addr> <heading> - < <file>`"
		gather         = "`gx tickets show <project:epic> --section Resolution`"
		closePointer   = "Close operation in [gx-tracker-maps.md](../gx-tracker-maps.md)"
	)
	doc := func(path string) string { return collapseSpace(readFile(t, path)) }
	// The address sits between the command and the heading, so a write with a
	// flag before the address does not match.
	replaceDecisions := regexp.MustCompile(`tickets section [^-\s]\S* "Decisions so far" -`)

	maps := doc("gx-tracker-maps.md")
	requirePhrases(t, "tracker Close", sectionAfter(t, maps, "- **Close**: ", "- **Amend**"), appendDecision,
		"every map ticket closes with `gx tickets resolve <addr> <file>`",
		"`## Resolution`", "exactly one of", "`## Decisions`", "`## Out of scope`",
		"appended to the map's Out of scope. Nothing goes to Decisions so far")
	if strings.Contains(maps, "--status done --commitless true") {
		t.Error("gx-tracker-maps.md still closes a map ticket with `set --status done`")
	}
	requirePhrases(t, "wayfinder Forked out", doc("gx-wayfinder/SKILL.md"),
		"close it with `gx tickets resolve` and an `## Out of scope` input")
	// Amend is the one operation that replaces a line, so only its bullet may
	// hold the command.
	amend := amendBullet(t, maps)
	if !replaceDecisions.MatchString(amend) {
		t.Error("tracker Amend lacks the command that replaces ## Decisions so far")
	}
	for _, path := range bundleMarkdownFiles(t) {
		text := doc(path)
		if path == "gx-tracker-maps.md" {
			text = strings.Replace(text, amend, "", 1)
		}
		if replaceDecisions.MatchString(text) {
			t.Errorf("%s replaces ## Decisions so far instead of appending", path)
		}
	}

	wayfinder := doc("gx-wayfinder/SKILL.md")
	work := sectionAfter(t, wayfinder, "### Work through the map", "The user may run unblocked tickets")
	requirePhrases(t, "wayfinder Work through the map", work, gather)
	requirePhrases(t, "wayfinder record the resolution",
		sectionAfter(t, work, "4. Record the resolution", "5. Add newly-surfaced"), closePointer)

	requirePhrases(t, "gx-design spec round",
		sectionAfter(t, designStep(t, "spec.md", "4"), "**One round = one closed ticket.**", "**2-round cap.**"), closePointer)
	requirePhrases(t, "gx-design review step",
		designStep(t, "review.md", "5"), gather)

	requirePhrases(t, "gx-code-review Close out",
		sectionAfter(t, doc("gx-code-review/SKILL.md"), "## 7. Close out", "## 8."), appendFile)
	requirePhrases(t, "gx-evolve step 7",
		sectionAfter(t, doc("gx-evolve/SKILL.md"), "## 7. Record in your own ticket", "## 8."), appendFile)
}

// The command stops reading flags at the address, so a later one is refused.
func TestSkillsPutSectionFlagsBeforeTheAddress(t *testing.T) {
	// An argument is a quoted heading, an <placeholder> or a bare word. The match
	// ends at a backtick, so prose that names a flag after a command is not seen.
	lateFlag := regexp.MustCompile("tickets section (?:--(?:append|clear|json) )*" +
		"(?:[^-\\s`\"<][^\\s`]*|<[^>`]*>[^\\s`]*)" +
		"(?: (?:\"[^\"`]*\"|<[^>`]*>|[^\\s`\"<]+))*? --(?:append|clear|json)\\b")
	for _, path := range bundleMarkdownFiles(t) {
		for _, bad := range lateFlag.FindAllString(collapseSpace(readFile(t, path)), -1) {
			t.Errorf("%s puts a section flag after the address: %q", path, bad)
		}
	}
}

func TestSubagentsReadLargeDocsWithRead(t *testing.T) {
	tracker := collapseSpace(readFile(t, "gx-local-tracker.md"))
	requirePhrases(t, "Skill conventions", sectionAfter(t, tracker, "## Skill conventions", "## Tool names"),
		"Read large docs with the file read tool (Read), one at a time", "not a shell command")

	const readRule = "read large files one at a time with Read"
	requirePhrases(t, "spec writer brief", designStep(t, "spec.md", "4"),
		readRule, "`gx tickets show <project:epic>`", "`gx tickets root`")
	requirePhrases(t, "first review brief", designStep(t, "review.md", "5"),
		readRule, "`gx tickets show <project:epic>`", `gx tickets section <project:epic> "Review findings" -`)
	requirePhrases(t, "second review brief", designStep(t, "review.md", "6a"),
		readRule, "`gx tickets show <project:epic>`", `gx tickets section <project:epic> "Re-review findings" -`)
}

func TestSkillConventionConfigFileRule(t *testing.T) {
	tracker := collapseSpace(readFile(t, "gx-local-tracker.md"))
	requirePhrases(t, "Skill conventions", sectionAfter(t, tracker, "## Skill conventions", "## Tool names"),
		"~/.config/gx/config.json", "holds secrets", "`gx config show`", "`gx config get <key>`", "`gx agent model <tier>`")
}

func TestMapNotesStayTrue(t *testing.T) {
	wayfinder := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
	requirePhrases(t, "Chart the map", collapseSpace(readFile(t, "gx-wayfinder/CHART.md")),
		"Check each factual Note against the code", "does not confirm it, file a `research` ticket")
	requirePhrases(t, "record the resolution", sectionAfter(t, wayfinder, "4. Record the resolution", "5. Add newly-surfaced"),
		"supersedes a Note", "rewrite that Note in place in this same step", "never append a correction under it")

	requirePhrases(t, "gx-design ticket.md", collapseSpace(readFile(t, "gx-design/ticket.md")),
		"supersedes a Note", "rewrite that Note in place")
}

func TestChartingAwaitsResearchBeforeClosing(t *testing.T) {
	chart := collapseSpace(readFile(t, "gx-wayfinder/CHART.md"))
	fire := strings.Index(chart, "Fire the research subagents")
	wait := strings.Index(chart, "[Skill conventions](../gx-local-tracker.md#skill-conventions), wait for every research subagent")
	closing := strings.Index(chart, "**Close the charting grilling.**")
	if fire < 0 || wait < fire || closing < wait {
		t.Errorf("Chart the map must fire research (%d), then wait (%d), then ask the closing round (%d)", fire, wait, closing)
	}
	requirePhrases(t, "Chart the map", chart,
		"Record the results on the map", "leaves its ticket open", "the closing summary says so",
		"decides no ticket itself", "ends with the run-end line")

	grilling := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	requirePhrases(t, "gx-grilling Closing", sectionAfter(t, grilling, "## Closing", "To ask, send"),
		"wait for every subagent you started whose answer can change what the grilling decided",
		"Record what it found, then close once")
}

func TestChartCreatesEmptyDecisionsSection(t *testing.T) {
	tracker := collapseSpace(readFile(t, "gx-tracker-maps.md"))
	requirePhrases(t, "tracker Chart operation", sectionAfter(t, tracker, "- **Chart**: ", "- **Child ticket**"),
		`gx tickets section --clear <project:epic> "Decisions so far"`,
		"Never run the clear form on an existing section")
	requirePhrases(t, "Chart the map", collapseSpace(readFile(t, "gx-wayfinder/CHART.md")),
		"[gx-tracker-maps.md](../gx-tracker-maps.md)")
}

func TestGxDesignSpecWriterReadsClosedTickets(t *testing.T) {
	step := designStep(t, "spec.md", "4")
	requirePhrases(t, "gx-design step 4", step,
		"`gx tickets show <project:epic> --brief`",
		"`gx tickets show <project:epic/NN>`",
		"Resolution points to a linked research file",
		"`git show <branch>:<path> > <scratchpad file>`")
	for _, banned := range []string{"resolution gist", "closed-ticket gists"} {
		if strings.Contains(step, banned) {
			t.Errorf("gx-design step 4 still has %q", banned)
		}
	}
}

func TestCodeAreasSavedBySpecStep(t *testing.T) {
	step := designStep(t, "spec.md", "4")
	requirePhrases(t, "gx-design step 4", step,
		`"Code areas"`, "no ticket plan file", "no `blocked_by`", "writes neither")
	requirePhrases(t, "gx-to-spec", collapseSpace(readFile(t, "gx-to-spec/SKILL.md")),
		"`gx tickets section <project:epic> \"Code areas\" -`",
		"### <area name>", "- Stories:", "- Files:", "- Test helpers:",
		"replaces the section", "With no map, write no section",
		"The spec file holds no file paths")
}

func TestSpecWriterNotes(t *testing.T) {
	step := designStep(t, "spec.md", "4")
	requirePhrases(t, "gx-design step 4", step,
		"`## Writer notes`", "](../gx-to-spec/SKILL.md)", "writes neither", "the one thing it does write", "Closed map tickets are still read in full")
	requirePhrases(t, "gx-to-spec", collapseSpace(readFile(t, "gx-to-spec/SKILL.md")),
		"`gx tickets section <project:epic> \"Writer notes\" -`", "`git rev-parse --short HEAD`", "the read list",
		"your own claims so far", "full path from the repo root", "Put no `## ` heading", "read it before step 1",
		"`git log <commit>..HEAD -- <file>`", "Closed map tickets are still read in full", "earlier notes that still hold plus your own",
		"With no map, write no notes", "`gx tickets section --clear <project:epic> \"Writer notes\"`", "only when the map has the section")
}

func TestGxDesignLayoutFocusChecksAgainstMock(t *testing.T) {
	requirePhrases(t, "gx-design step 4", designStep(t, "spec.md", "4"),
		"never a layout, spacing, placement, Tab order or focus choice",
		"read the stored mock state that shows the part and the renderer code that draws it",
		"in Code areas as a claim with file and function",
		"writes no spec and returns it as a design question with a suggested answer",
		"cites the mock state and does not ask")
	requirePhrases(t, "gx-to-spec", collapseSpace(readFile(t, "gx-to-spec/SKILL.md")),
		"## Layout, spacing and focus are checked against the mock",
		"read the stored mock state that shows the part", "the renderer code that draws it",
		"in Code areas as a claim", "write no spec", "with a suggested answer",
		"cite the mock state and do not ask")
}

func TestGxDesignClaimRules(t *testing.T) {
	claims := collapseSpace(readFile(t, "gx-design/claims.md"))
	requirePhrases(t, "gx-design Claim cards", sectionAfter(t, claims, "## Claim cards", "## Scope answers"),
		"at the end of the first question card's body", "recommendation line", "`gx-question` block",
		"`**Not verified** (information, no answer needed)`",
		"nowhere else", "no `---` line", `"Decided unless you object" heading`, "With no not verified claim", "in the same step that takes the reply", "before the next claim round starts", "to match it first")
	requirePhrases(t, "gx-design claim fix in the Design", sectionAfter(t, claims, "## Claim check", "## Claim cards"),
		"a file the Design already changes", "no follow-up", "recorded in the Design's decisions")
	requirePhrases(t, "gx-design ticket.md", collapseSpace(readFile(t, "gx-design/ticket.md")),
		"claim list: each claim, its proof (a file, a command or a probe) and the commit")
	requirePhrases(t, "gx-design claim check", sectionAfter(t, claims, "## Claim check", "## Claim cards"),
		"`## Claim list`", "`gx agent model worker`",
		"`claim check pass 1`", "`claim check pass 2`", "`claim_check_1`", "`claim_check_2`",
		"`<root>/<map-slug>/claim-check/pass-1.md`", "`pass-2.md`", "[claim-check.md](claim-check.md)", "values stored per source", "one sample per source",
		"`gx agent context-window --fits claim-check`", "not a `--design-step` value", "`--allow-backward`")
	if _, err := os.Stat("gx-design/claim-check.md"); err != nil {
		t.Errorf("claim-check.md link does not resolve: %v", err)
	}
	requirePhrases(t, "rubric", collapseSpace(readFile(t, "gx-design/review-rubric.md")),
		"Read the map's `## Claim list`", "rest on a claim that is missing from it or weak",
		"Do not check a verified claim again")
}

// A missing `<epic>-impl` branch is normal, so the check must not exit non-zero.
func TestGxDesignImplBranchCheck(t *testing.T) {
	design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	for branch, text := range map[string]string{
		"<branch>":       sectionAfter(t, design, "1. **After Branch.**", "2. **No map yet.**"),
		"<first-branch>": sectionAfter(t, design, "8. **No first Slice branch**", "9. **Otherwise**"),
	} {
		requirePhrases(t, "gx-design "+branch, text, "branch --list "+branch, "empty output means", "is missing")
	}
	if strings.Contains(designAll(t), "rev-parse --verify refs/heads/<epic>-impl") {
		t.Error("gx-design still checks the branch with a command that fails when it is missing")
	}
}

func TestGxDesignMovesToCreateTicketsBeforePlanning(t *testing.T) {
	step := designStep(t, "slices.md", "7")
	move := strings.Index(step, "--design-step create-tickets")
	plan := strings.Index(step, "(../gx-to-tickets/SKILL.md)")
	if move < 0 || plan < 0 || move > plan {
		t.Errorf("gx-design step 7 must set create-tickets (at %d) before planning (at %d)", move, plan)
	}
}

func amendBullet(t *testing.T, maps string) string {
	t.Helper()
	return sectionAfter(t, sectionAfter(t, maps, "- **Amend**: ", "## "), "- **Amend**: ", "- **")
}

func TestAmendClosedDecision(t *testing.T) {
	doc := func(path string) string { return collapseSpace(readFile(t, path)) }

	maps := doc("gx-tracker-maps.md")
	requirePhrases(t, "tracker intro", sectionAfter(t, maps, "# gx tracker", "## Map epics"), "close or amend")
	requirePhrases(t, "tracker operations", maps, "chart, claim, close, amend and frontier")
	requirePhrases(t, "tracker Chart", sectionAfter(t, maps, "- **Chart**: ", "- **Child ticket**"),
		"as **Close** says", "Only **Amend** replaces a line")
	requirePhrases(t, "tracker Amend", amendBullet(t, maps),
		"changes a closed map ticket's decision, before or after the spec exists",
		"Rewrite the ticket's Resolution",
		"`Changed <YYYY-MM-DD>: was <old value>`",
		"Keep earlier Changed lines",
		"do not reopen or reclaim it",
		"in place, never add a second line",
		`gx tickets section <project:epic> "Decisions so far" - < <file>`,
		"Search for the old value",
		"Destination, Notes, Decisions so far, Not yet specified, Out of scope",
		"other closed tickets' Resolutions",
		"open tickets' Questions",
		"edit the spec too",
		"prints only the section",
		"each ticket's block starts with an `<addr> <title>` header line",
		"never write it back",
		"Before any rewrite or brief, list what is affected",
		"one list of ticket addresses plus the map sections to edit",
		"names every ticket on the list and says the list is complete",
		"report it and why the search missed it")
	requirePhrases(t, "tracker Amend step 1", sectionAfter(t, amendBullet(t, maps), "1. Before any rewrite", "2. Rewrite"),
		"Destination, Notes, Decisions so far, Not yet specified, Out of scope", "every closed ticket's Resolution", "open tickets' Questions")
	requirePhrases(t, "gx-design amend-spec", doc("gx-design/amend-spec.md"), "Build **Amend**'s list first")
	if strings.Contains(amendBullet(t, maps), "A section read of one ticket, and each block") {
		t.Error("tracker Amend still says a one-ticket section read has a header line")
	}

	wayfinder := doc("gx-wayfinder/SKILL.md")
	const link = "Close check in [gx-tracker-maps.md](../gx-tracker-maps.md)"
	requirePhrases(t, "wayfinder Work through the map",
		sectionAfter(t, wayfinder, "5. Add newly-surfaced", "The user may run unblocked tickets"),
		"changes a closed ticket's decision", link)
	requirePhrases(t, "tracker Close", sectionAfter(t, maps, "- **Close**:", "- **Amend**"),
		"Search the closed Resolutions", "`Amends: <addr>[, <addr>]`", "`Amends: none`", "Run **Amend** for each")

	grilling := doc("gx-grilling/SKILL.md")
	requirePhrases(t, "gx-grilling later correction",
		sectionAfter(t, grilling, "A correction that arrives in a later reply", "Once the spec exists"),
		"changes a closed map ticket's decision", link)
}

func TestDataFromToolResearchRule(t *testing.T) {
	wayfinder := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
	types := sectionAfter(t, wayfinder, "## Ticket Types", "## Fog of war")
	requirePhrases(t, "gx-wayfinder Research", sectionAfter(t, types, "- **Research**", "- **Prototype**"),
		"picks how to get data from a tool", "its Question also asks",
		"non-interactive interfaces", "documented interfaces", "its terms",
		"Naming candidates does not limit the comparison")

	requirePhrases(t, "gx-research", collapseSpace(readFile(t, "gx-research/SKILL.md")),
		"picks how to get data from a tool", "non-interactive interfaces", "documented interfaces",
		"terms of service or usage policy", "even when the question names only some candidates",
		"compare what you find with the named ones", "say so and name where you looked")
}

func TestGxGrillingSpendCard(t *testing.T) {
	grilling := collapseSpace(readFile(t, "gx-grilling/SKILL.md"))
	_, rest, found := strings.Cut(grilling, "## Sourced facts")
	if !found {
		t.Fatal("gx-grilling/SKILL.md has no Sourced facts section")
	}
	requirePhrases(t, "gx-grilling spend card", sectionAfter(t, rest, "## Spending money or usage limit", "## Closing"),
		"spend money or usage limit, of any amount", "its own card", `never a "decided unless you object" default`,
		"first card", "all five",
		"cost estimate", "worked out from", "time the work takes",
		"share of the usage limit left", "checked before the card is sent",
		"What each result would change", "cheaper option",
		"`gx usage refresh`", "`gx usage summary`", "percent **used**", "100 minus used",
		"harness that will do the spending",
		"unknown and why", "there is none", "Do not send the card until")
}

func TestInitiativeSkillText(t *testing.T) {
	t.Run("WayfinderOutOfScopeAsksThreeValueScope", func(t *testing.T) {
		text := collapseSpace(readFile(t, "gx-wayfinder/SKILL.md"))
		sec := sectionAfter(t, text, "## Out of scope Fog only", "A Design source map")
		requirePhrases(t, "wayfinder Out of scope", sec,
			"In a map with `initiative:`", "three-value scope question", "gx initiatives deferred add",
			"`unplaced`", `"deferred to <milestone>, see the Initiative"`)
		requirePhrases(t, "wayfinder README", collapseSpace(readFile(t, "gx-wayfinder/README.md")),
			"gx initiatives deferred add")
	})

	t.Run("NamesVerbsOnly", func(t *testing.T) {
		for _, path := range []string{"gx-design/SKILL.md", "gx-wayfinder/SKILL.md"} {
			text := readFile(t, path)
			for _, bad := range []string{"| to:", "| state:"} {
				if strings.Contains(text, bad) {
					t.Errorf("%s hand-formats an Initiative line (%q)", path, bad)
				}
			}
		}
	})
}
