package skilltext

import (
	"fmt"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/ticketspec"
)

// The main session and a writer each read only their own files, so each stays
// small.
func TestToTicketsFileSizes(t *testing.T) {
	for name, maxBytes := range map[string]int{"SKILL.md": 17000, "publishing.md": 12500, "writer.md": 15500, "writer-checks.md": 7000} {
		if got := len(readFile(t, "gx-to-tickets/"+name)); got > maxBytes {
			t.Errorf("gx-to-tickets/%s has %d bytes, want at most %d", name, got, maxBytes)
		}
	}
}

// "Slice" is the implementation epic of a Design, never a ticket or a test cycle.
func TestSliceMeansOnlyTheDesignSlice(t *testing.T) {
	for _, file := range []string{
		"gx-to-tickets/SKILL.md", "gx-to-tickets/publishing.md", "gx-to-tickets/wide-refactors.md",
		"gx-tdd/SKILL.md", "gx-wayfinder/SKILL.md", "gx-design/SKILL.md", "judge_prompt.go", "gx.md",
	} {
		text := strings.ToLower(normalizeSpace(readFile(t, file)))
		for _, bad := range []string{"vertical slice", "vertical-slice", "slicing", "pre-slice", "slices of a build"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s holds %q", file, bad)
			}
		}
	}
}

// draft can plan a name other than <design>-impl, which verify-plan refuses, and
// it runs before publish prints any name.
func TestToTicketsVerifyPlanTakesTheDraftedSliceName(t *testing.T) {
	publishing := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	requirePhrases(t, "publishing.md verify tickets",
		sectionAfter(t, publishing, "**Plan the verify tickets**", "**Verify acceptance criteria"),
		"`gx tickets verify-plan <project:slice-epic>", "`slice 1:`")
	requirePhrases(t, "publishing.md <slice-epic>",
		sectionAfter(t, publishing, "## 3. Publish the tickets", "Before you publish"),
		"`draft` or `publish` printed")
}

// The keys, commands and printed lines are what gx and the Agent read, so the
// skill names them exactly.
func TestToTicketsSplitRules(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/splitting.md",
		"## When to split", "## Plan keys", "## Slice rules", "## Confirm the split",
		"`slices:`", "`delivers`", "`refactor: true`", "`no_split_reason`",
		"`needs`", "titles of earlier Slices",
		"A Design has no split card and no create-tickets quiz", "`## Split details`",
		"`gx tickets draft confirm-split <project:epic>`",
		"`split card: needed`", "`split card: not needed`",
		fmt.Sprintf("%d estimated changed code files", ticketspec.SplitLimitFiles))

	const pointer = "[splitting.md](splitting.md)"
	publishing := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	requirePhrases(t, "publishing.md step 1",
		sectionAfter(t, publishing, "## 1. Draft and hand in", "**No `writer` in the plan**"),
		"`split card: needed`", pointer)
	requirePhrases(t, "publishing.md quiz",
		sectionAfter(t, publishing, "## 2. Quiz the user", "## 3. Publish the tickets"),
		"Always skip it for a Design", "With no Design, skip the quiz unless one of these triggers fires")
	checkAnchors(t, "gx-design/final-review.md",
		"always takes one of the 10 lines", "regroup the Slices", "`no_split_reason`",
		"(../gx-to-tickets/splitting.md#confirm-the-split)")
	rules := normalizeSpace(readFile(t, "gx-to-tickets/retry-and-resume.md"))
	requirePhrases(t, "retry-and-resume Resume a draft",
		sectionAfter(t, rules, "## Resume a draft", "start writer N"),
		"`split card: needed`", "(splitting.md#confirm-the-split)")
	requirePhrases(t, "retry-and-resume intro",
		sectionAfter(t, rules, "# Retry and resume", "## A writer failed"),
		"The one pause is the [Final review]")
}

// An interrupted publish must still read as unfinished, and a second publish
// is the way to finish it.
func TestToTicketsSplitPublishRules(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/splitting.md",
		"## Publish a split", "`## Slices`", "keyed by epic name", "`gx tickets verify-plan` once per Slice",
		"A pure refactor Slice gets a code review and no verify ticket", "first Slice last")
	checkAnchors(t, "gx-to-tickets/publishing.md", "(splitting.md#publish-a-split)")

	rules := normalizeSpace(readFile(t, "gx-to-tickets/retry-and-resume.md"))
	resume := sectionAfter(t, rules, "## Published but not opened", "\x00")
	requirePhrases(t, "retry-and-resume Published but not opened", resume,
		"Run the same `publish` again", "no user-visible behaviour", "no spec")
	if strings.Contains(resume, "duplicates every ticket") {
		t.Error("retry-and-resume.md still says a second publish duplicates every ticket")
	}
}

// gx matches writers to subagents by name, so the names are exact.
func TestToTicketsWriterLaunch(t *testing.T) {
	publishing := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	for _, anchor := range []string{
		"one writer subagent per `writer` number",
		"run them in waves",
		"`gx agent model worker`",
		"`description` starts with `writer N`",
		"`subagent_type: gx-writer`",
		"`task_name: writer_N`",
		"`fork_turns: none`",
		"the full path of [writer.md](writer.md)",
		"[writer-checks.md](writer-checks.md)",
		"the exact submit command, `gx tickets draft submit <project:epic> <slug>`",
	} {
		if got := strings.Count(publishing, anchor); got != 1 {
			t.Errorf("gx-to-tickets/publishing.md has %d copies of %q, want 1", got, anchor)
		}
	}
	if strings.Contains(readFile(t, "gx-to-tickets/writer.md"), ".log`") {
		t.Error("gx-to-tickets/writer.md still asks for a writer log file")
	}
}

func TestToTicketsCodeAreas(t *testing.T) {
	skill := normalizeSpace(readFile(t, "gx-to-tickets/SKILL.md"))
	for _, anchor := range []string{
		`"Code areas"`, "`area`", "`none`", "do not explore the whole code again",
		"With no section, explore the code yourself",
	} {
		if !strings.Contains(skill, anchor) {
			t.Errorf("gx-to-tickets/SKILL.md lacks %q", anchor)
		}
	}
	checkAnchors(t, "gx-to-tickets/writer.md", "`## Area pointers`")
}

// A writer has only a skeleton title, so the prompt carries the scope. Codex
// prints "model effort", so the output is not one model name.
func TestToTicketsWriterPromptAndModel(t *testing.T) {
	publishing := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	requirePhrases(t, "gx-to-tickets writer Model",
		sectionAfter(t, publishing, "- **Model**", "- **Name**"),
		"first word is `model`", "second word, if any, is `reasoning_effort`",
		"empty output, leave out both", "(../gx-local-tracker.md#skill-conventions)")
	requirePhrases(t, "gx-to-tickets writer Prompt",
		sectionAfter(t, publishing, "- **Prompt**", "Print `writers started"),
		"the scope of each ticket")

	rules := normalizeSpace(readFile(t, "gx-to-tickets/retry-and-resume.md"))
	requirePhrases(t, "retry-and-resume Resume a draft",
		sectionAfter(t, rules, "## Resume a draft", "## Published but not opened"),
		"[publishing.md](publishing.md) step 1")
}

// Parallel writers cannot see each other, so shared names and edges come from
// the prompt.
func TestToTicketsWriterContracts(t *testing.T) {
	publishing := normalizeSpace(readFile(t, "gx-to-tickets/publishing.md"))
	requirePhrases(t, "gx-to-tickets writer Prompt",
		sectionAfter(t, publishing, "- **Prompt**", "Print `writers started"),
		"`contracts.md`", "direct blockers")
	requirePhrases(t, "writer.md steps",
		sectionAfter(t, normalizeSpace(readFile(t, "gx-to-tickets/writer.md")), "## Writer steps", "## Read once"),
		"contracts list exactly", "a shared name the list lacks")
}

// A failed writer and a resumed run follow one file, which the publishing steps
// and gx-design step 7 point at.
func TestToTicketsRetryAndResume(t *testing.T) {
	rules := normalizeSpace(readFile(t, "gx-to-tickets/retry-and-resume.md"))
	for _, anchor := range []string{
		"`gx tickets draft resume <project:epic>`",
		"`gx tickets draft retry <project:epic> <slug>...`",
		"`gx tickets draft takeover <project:epic> <slug>...`",
		"`writer_N_2`", `"Main agent"`,
	} {
		if got := strings.Count(rules, anchor); got != 1 {
			t.Errorf("gx-to-tickets/retry-and-resume.md has %d copies of %q, want 1", got, anchor)
		}
	}
	design := collapseSpace(readFile(t, "gx-design/SKILL.md"))
	requirePhrases(t, "gx-design step 7 condition", sectionAfter(t, design, "7. **No first Slice epic", "8. **No first Slice branch**"),
		"`design_step` is `create-tickets` and the first Slice epic is still `draft`", "[slices.md](slices.md)")
	requirePhrases(t, "gx-design step 7", designStep(t, "slices.md", "7"),
		"(../gx-to-tickets/retry-and-resume.md)")
}

// A ticket writer reads writer.md and writer-checks.md alone, so the two are self-contained.
func TestToTicketsWriterFile(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/writer.md",
		"<ticket-template>", "</ticket-template>", "`pnpm exec <bin>`", "`rg <pattern>", "`fd <name>`", "`proc-cap`")
	if got := strings.Count(readFile(t, "gx-to-tickets/writer.md"), "`draft-parts-<slug>.md`"); got != 1 {
		t.Errorf("gx-to-tickets/writer.md names the writer file %d times, want 1", got)
	}
	if !strings.Contains(readFile(t, "gx-to-tickets/SKILL.md"), "](writer.md)") {
		t.Error("gx-to-tickets/SKILL.md does not link writer.md")
	}
}
